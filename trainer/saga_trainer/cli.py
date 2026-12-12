"""Command-line entry point: ``python -m saga_trainer /jobs/<job_id>/job.json``.

Reads job.json, runs one command, writes the result file into the job folder and exits with
0 (ok), 2 (invalid input), 3 (training failed) or 1 (unexpected error).
"""

from __future__ import annotations

import json
import os
import sys
import traceback
from pathlib import Path, PurePosixPath, PureWindowsPath
from typing import Any, Callable, Mapping

from saga_trainer import TRAINER_VERSION, blobs, forest, metrics, mlp
from saga_trainer.errors import EXIT_UNEXPECTED, InvalidInput, TrainerError
from saga_trainer.task import TASKS, Task, get_task, read_csv

JOB_SCHEMA = "saga.fl.job/v1"
DEFAULT_OUTPUT = "result.json"
MODEL_KINDS = ("mlp", "random_forest")
MAX_JOB_BYTES = 1024 * 1024


class Job:
    def __init__(self, raw: Mapping[str, Any], folder: Path) -> None:
        self.raw = raw
        self.folder = folder
        self.command: str = raw["command"]
        self.hyperparams: Mapping[str, Any] = raw.get("hyperparams") or {}
        self.inputs: Mapping[str, Any] = raw.get("inputs") or {}
        origin = raw.get("origin")
        self.origin: str = origin if isinstance(origin, str) else ""
        if not isinstance(self.hyperparams, dict):
            raise InvalidInput("hyperparams must be an object")
        if not isinstance(self.inputs, dict):
            raise InvalidInput("inputs must be an object")

    @property
    def task(self) -> Task:
        return get_task(self.raw.get("task"))

    @property
    def model_kind(self) -> str | None:
        kind = self.raw.get("model_kind")
        if kind is None:
            return None
        if kind not in MODEL_KINDS:
            raise InvalidInput(f"unknown model_kind {kind!r}")
        return kind

    def path(self, name: str, *, required: bool = True) -> Path | None:
        rel = self.inputs.get(name)
        if rel is None:
            if required:
                raise InvalidInput(f"missing input {name!r}")
            return None
        return resolve_in_folder(self.folder, rel, what=f"input {name!r}", must_exist=True)


def _safe_relative(rel: Any, what: str) -> str:
    if not isinstance(rel, str) or rel == "" or "\x00" in rel:
        raise InvalidInput(f"{what} must be a non-empty relative path")
    posix, win = PurePosixPath(rel), PureWindowsPath(rel)
    if posix.is_absolute() or win.is_absolute() or win.drive or ".." in posix.parts or ".." in win.parts:
        raise InvalidInput(f"{what} must be a relative path inside the job folder")
    return rel


def resolve_in_folder(folder: Path, rel: Any, *, what: str, must_exist: bool) -> Path:
    rel = _safe_relative(rel, what)
    root = folder.resolve()
    path = (root / rel).resolve()
    if path != root and root not in path.parents:
        raise InvalidInput(f"{what} escapes the job folder")
    if must_exist and not path.is_file():
        raise InvalidInput(f"{what} not found: {rel}")
    return path


def load_job(job_path: Path) -> dict[str, Any]:
    try:
        if job_path.stat().st_size > MAX_JOB_BYTES:
            raise InvalidInput("job.json is too large")
        raw = json.loads(job_path.read_text(encoding="utf-8"))
    except OSError as exc:
        raise InvalidInput(f"cannot read job file: {exc.strerror}") from None
    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise InvalidInput(f"job file is not valid JSON: {exc}") from None
    if not isinstance(raw, dict):
        raise InvalidInput("job file must hold a JSON object")
    if raw.get("schema") != JOB_SCHEMA:
        raise InvalidInput(f"unsupported job schema {raw.get('schema')!r}")
    if raw.get("command") not in COMMANDS:
        raise InvalidInput(f"unknown command {raw.get('command')!r}")
    return raw


# ---------------------------------------------------------------------------- shared helpers


def predict_scores(blob: Mapping[str, Any], X) -> Any:
    if blobs.blob_kind(blob) == "mlp":
        return mlp.predict_proba(blob, X)
    return forest.predict_proba(blob, X)


def _check_kind(job: Job, blob: Mapping[str, Any]) -> None:
    kind = job.model_kind
    if kind is not None and blobs.blob_kind(blob) != kind:
        raise InvalidInput(f"model is {blobs.blob_kind(blob)}, but the job's model_kind is {kind}")


def evaluate_metrics(blob: Mapping[str, Any], y, X) -> dict[str, Any]:
    scores = predict_scores(blob, X)
    return {
        "auc": metrics.auc(y, scores),
        "accuracy": metrics.accuracy(y, scores),
        "f1": metrics.f1(y, scores),
        "n": int(y.size),
    }


# ---------------------------------------------------------------------------- commands


def cmd_info(job: Job) -> dict[str, Any]:
    return {
        "ok": True,
        "trainer_version": TRAINER_VERSION,
        "tasks": sorted(TASKS),
        "model_kinds": list(MODEL_KINDS),
    }


def cmd_train(job: Job) -> dict[str, Any]:
    task = job.task
    kind = job.model_kind
    if kind is None:
        raise InvalidInput("train needs a model_kind")
    train_path = job.path("train")
    holdout_path = job.path("holdout")
    test_path = job.path("test", required=False)
    model_path = job.path("model", required=False) if kind == "mlp" else None

    global_blob = None
    if model_path is not None:
        global_blob = blobs.load_blob(model_path, task)
        _check_kind(job, global_blob)

    train = read_csv(task, train_path, labelled=True)
    holdout = read_csv(task, holdout_path, labelled=True)
    test = read_csv(task, test_path, labelled=True) if test_path else None

    if kind == "mlp":
        params = mlp.parse_params(job.hyperparams, global_blob)
        blob, loss = mlp.train(task, train, params, global_blob, origin=job.origin)
    else:
        blob, loss = forest.train(task, train, forest.parse_params(job.hyperparams), origin=job.origin)

    scores = predict_scores(blob, holdout.X)
    out_metrics: dict[str, Any] = {
        "holdout_auc": metrics.auc(holdout.y, scores),
        "holdout_accuracy": metrics.accuracy(holdout.y, scores),
        "train_loss": loss,
    }
    if test is not None:
        out_metrics["test_auc"] = metrics.auc(test.y, predict_scores(blob, test.X))
    return {"ok": True, "model": blob, "n_samples": train.n, "metrics": out_metrics}


def _parse_updates(job: Job) -> list[tuple[Path, int]]:
    updates = job.inputs.get("updates")
    if not isinstance(updates, list) or not updates:
        raise InvalidInput("aggregate needs a non-empty updates list")
    out = []
    for i, u in enumerate(updates):
        if not isinstance(u, dict):
            raise InvalidInput(f"updates[{i}] must be an object")
        n = u.get("n_samples")
        if not isinstance(n, int) or isinstance(n, bool) or n <= 0:
            raise InvalidInput(f"updates[{i}].n_samples must be a positive integer")
        path = resolve_in_folder(job.folder, u.get("file"), what=f"updates[{i}].file", must_exist=True)
        out.append((path, n))
    return out


def cmd_aggregate(job: Job) -> dict[str, Any]:
    task = job.task
    entries = _parse_updates(job)
    updates = [blobs.load_blob(path, task) for path, _ in entries]
    n_samples = [n for _, n in entries]
    kinds = {blobs.blob_kind(u) for u in updates}
    if len(kinds) != 1:
        raise InvalidInput("updates mix model formats")
    for u in updates:
        _check_kind(job, u)
    model_path = job.path("model", required=False)
    if model_path is not None:
        _check_kind(job, blobs.load_blob(model_path, task))  # validated; FedAvg and the merge don't use it

    if kinds == {"mlp"}:
        blob = mlp.aggregate(task, updates, n_samples)
    else:
        params = forest.parse_params(job.hyperparams)
        blob = forest.aggregate(task, updates, n_samples, params.max_total_trees)
    return {"ok": True, "model": blob, "n_contributors": len(updates), "n_samples_total": sum(n_samples)}


def cmd_evaluate(job: Job) -> dict[str, Any]:
    task = job.task
    blob = blobs.load_blob(job.path("model"), task)
    _check_kind(job, blob)
    holdout = read_csv(task, job.path("holdout"), labelled=True)
    test_path = job.path("test", required=False)
    out = evaluate_metrics(blob, holdout.y, holdout.X)
    if test_path is not None:
        test = read_csv(task, test_path, labelled=True)
        out["test_auc"] = metrics.auc(test.y, predict_scores(blob, test.X))
    return {"ok": True, "metrics": out}


def cmd_predict(job: Job) -> dict[str, Any]:
    task = job.task
    blob = blobs.load_blob(job.path("model"), task)
    _check_kind(job, blob)
    rows = read_csv(task, job.path("predict"), labelled=False)
    scores = predict_scores(blob, rows.X) if rows.n else []
    assert rows.row_ids is not None
    return {
        "ok": True,
        "predictions": [{"row_id": rid, "score": float(s)} for rid, s in zip(rows.row_ids, scores)],
    }


COMMANDS: dict[str, Callable[[Job], dict[str, Any]]] = {
    "info": cmd_info,
    "train": cmd_train,
    "aggregate": cmd_aggregate,
    "evaluate": cmd_evaluate,
    "predict": cmd_predict,
}


# ---------------------------------------------------------------------------- main


def _write_result(folder: Path, output: str, result: Mapping[str, Any]) -> None:
    path = resolve_in_folder(folder, output, what="output", must_exist=False)
    tmp = path.with_name(path.name + ".tmp")
    tmp.write_text(json.dumps(result, separators=(",", ":"), allow_nan=False), encoding="utf-8")
    os.replace(tmp, path)


def run(job_path: Path) -> tuple[int, str, dict[str, Any]]:
    """Run a job; returns (exit code, output name, result)."""
    output = DEFAULT_OUTPUT
    try:
        raw = load_job(job_path)
        if "output" in raw:
            output = _safe_relative(raw["output"], "output")  # an invalid name keeps result.json
        job = Job(raw, job_path.parent)
        return 0, output, COMMANDS[job.command](job)
    except TrainerError as exc:
        return exc.exit_code, output, {"ok": False, "error": str(exc)}
    except Exception as exc:  # noqa: BLE001 - report anything else as unexpected
        traceback.print_exc(file=sys.stderr)
        return EXIT_UNEXPECTED, output, {"ok": False, "error": f"unexpected error: {type(exc).__name__}: {exc}"}


def main(argv: list[str] | None = None) -> int:
    args = sys.argv[1:] if argv is None else argv
    if len(args) != 1:
        print("usage: python -m saga_trainer /jobs/<job_id>/job.json", file=sys.stderr)
        return 2
    job_path = Path(args[0])
    code, output, result = run(job_path)
    try:
        _write_result(job_path.parent, output, result)
    except Exception as exc:  # noqa: BLE001
        print(f"cannot write result: {exc}", file=sys.stderr)
        return code or EXIT_UNEXPECTED
    if not result.get("ok"):
        print(result.get("error"), file=sys.stderr)
    return code
