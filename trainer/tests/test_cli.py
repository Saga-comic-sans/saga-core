"""End-to-end: run ``python -m saga_trainer job.json`` as a subprocess, as the container does."""

import json
import os
import subprocess
import sys
from pathlib import Path

import pytest
from conftest import LABELLED_HEADER, PREDICT_HEADER, TRAINER_ROOT, make_rows, write_rows

from saga_trainer import blobs


def run_job(folder: Path, job: dict, name: str = "job.json") -> tuple[int, dict]:
    job = {"schema": "saga.fl.job/v1", "job_id": "test-job", "output": "result.json", **job}
    (folder / name).write_text(json.dumps(job))
    out = folder / job["output"]
    if out.exists():
        out.unlink()
    env = dict(os.environ, PYTHONPATH=str(TRAINER_ROOT))
    proc = subprocess.run(
        [sys.executable, "-m", "saga_trainer", str(folder / name)],
        cwd=TRAINER_ROOT, env=env, capture_output=True, text=True, timeout=120,
    )
    result = json.loads(out.read_text()) if out.exists() else None
    return proc.returncode, result


@pytest.fixture
def job_dir(tmp_path):
    write_rows(tmp_path / "train.csv", LABELLED_HEADER, make_rows(150, 1))
    write_rows(tmp_path / "holdout.csv", LABELLED_HEADER, make_rows(60, 2))
    write_rows(tmp_path / "test.csv", LABELLED_HEADER, make_rows(60, 3))
    predict_rows = [dict(r, row_id=f"patient-{i}", resp_rate="") for i, r in enumerate(make_rows(5, 4))]
    predict_rows[0]["heart_rate"] = ""
    write_rows(tmp_path / "predict.csv", PREDICT_HEADER, predict_rows)
    (tmp_path / "updates").mkdir()
    return tmp_path


def test_info(tmp_path):
    code, result = run_job(tmp_path, {"command": "info"})
    assert code == 0
    assert result == {"ok": True, "trainer_version": "1.0.0", "tasks": ["critical_risk"],
                      "model_kinds": ["mlp", "random_forest"]}


@pytest.mark.parametrize("kind", ["mlp", "random_forest"])
def test_train_aggregate_evaluate_predict(job_dir, kind):
    base = {"task": "critical_risk", "model_kind": kind}
    hyper = {"local_epochs": 2} if kind == "mlp" else {"n_estimators": 3}

    # train at two "hospitals"
    for origin, seed in (("node-a", 42), ("node-b", 42)):
        code, result = run_job(job_dir, {
            **base, "command": "train", "origin": origin, "hyperparams": {**hyper, "unknown_knob": 1},
            "inputs": {"train": "train.csv", "holdout": "holdout.csv", "test": "test.csv"},
        })
        assert code == 0, result
        assert result["ok"] is True and result["n_samples"] == 150
        assert set(result["metrics"]) == {"holdout_auc", "holdout_accuracy", "train_loss", "test_auc"}
        assert 0.0 <= result["metrics"]["holdout_auc"] <= 1.0
        (job_dir / "updates" / f"{origin}.json").write_text(blobs.dumps(result["model"]))

    # aggregate
    code, result = run_job(job_dir, {
        **base, "command": "aggregate", "hyperparams": {"max_total_trees": 4},
        "inputs": {"updates": [{"file": "updates/node-a.json", "n_samples": 150},
                               {"file": "updates/node-b.json", "n_samples": 50}]},
    })
    assert code == 0, result
    assert result["n_contributors"] == 2 and result["n_samples_total"] == 200
    if kind == "random_forest":
        assert len(result["model"]["trees"]) == 4
    (job_dir / "model_in.json").write_text(blobs.dumps(result["model"]))

    # a second MLP round starts from the global model
    if kind == "mlp":
        code, result = run_job(job_dir, {
            **base, "command": "train", "origin": "node-a", "hyperparams": hyper,
            "inputs": {"train": "train.csv", "holdout": "holdout.csv", "model": "model_in.json"},
        })
        assert code == 0, result
        assert "test_auc" not in result["metrics"]

    # evaluate
    code, result = run_job(job_dir, {
        **base, "command": "evaluate",
        "inputs": {"model": "model_in.json", "holdout": "holdout.csv", "test": "test.csv"},
    })
    assert code == 0, result
    assert set(result["metrics"]) == {"auc", "accuracy", "f1", "n", "test_auc"}
    assert result["metrics"]["n"] == 60

    # predict
    code, result = run_job(job_dir, {
        **base, "command": "predict", "inputs": {"model": "model_in.json", "predict": "predict.csv"},
    })
    assert code == 0, result
    assert [p["row_id"] for p in result["predictions"]] == [f"patient-{i}" for i in range(5)]
    assert all(0.0 <= p["score"] <= 1.0 for p in result["predictions"])


def test_bad_blob_exits_2(job_dir):
    blob = {"format": "saga.mlp/v1", "trainer_version": "1.0.0", "task": "critical_risk",
            "features": ["age"], "hidden_layers": [1], "activation": "relu",
            "coefs": [[[0.0]], [[0.0]]], "intercepts": [[0.0], [0.0]]}
    (job_dir / "model_in.json").write_text(json.dumps(blob))
    code, result = run_job(job_dir, {
        "command": "evaluate", "task": "critical_risk",
        "inputs": {"model": "model_in.json", "holdout": "holdout.csv"},
    })
    assert code == 2
    assert result["ok"] is False and "feature list" in result["error"]

    (job_dir / "model_in.json").write_text('{"format": "saga.mlp/v1", "x": NaN}')
    code, result = run_job(job_dir, {
        "command": "predict", "task": "critical_risk", "inputs": {"model": "model_in.json", "predict": "predict.csv"},
    })
    assert code == 2 and result["ok"] is False

    (job_dir / "model_in.json").write_text(" " * (blobs.MAX_BLOB_BYTES + 1) + "{}")
    code, result = run_job(job_dir, {
        "command": "predict", "task": "critical_risk", "inputs": {"model": "model_in.json", "predict": "predict.csv"},
    })
    assert code == 2 and "byte limit" in result["error"]


@pytest.mark.parametrize("job", [
    {"command": "dance"},
    {"command": "train", "task": "critical_risk", "model_kind": "svm",
     "inputs": {"train": "train.csv", "holdout": "holdout.csv"}},
    {"command": "train", "task": "other", "model_kind": "mlp",
     "inputs": {"train": "train.csv", "holdout": "holdout.csv"}},
    {"command": "train", "task": "critical_risk", "model_kind": "mlp", "inputs": {"train": "train.csv"}},
    {"command": "train", "task": "critical_risk", "model_kind": "mlp",
     "inputs": {"train": "../train.csv", "holdout": "holdout.csv"}},
    {"command": "train", "task": "critical_risk", "model_kind": "mlp",
     "inputs": {"train": "/etc/passwd", "holdout": "holdout.csv"}},
    {"command": "train", "task": "critical_risk", "model_kind": "mlp", "hyperparams": {"learning_rate": -1},
     "inputs": {"train": "train.csv", "holdout": "holdout.csv"}},
])
def test_invalid_jobs_exit_2(job_dir, job):
    code, result = run_job(job_dir, job)
    assert code == 2
    assert result["ok"] is False and result["error"]


def test_wrong_schema_and_output_outside_the_folder(job_dir):
    code, result = run_job(job_dir, {"command": "info", "schema": "saga.fl.job/v0"})
    assert code == 2 and result["ok"] is False
    code, result = run_job(job_dir, {"command": "info", "output": "../result.json"})
    assert code == 2
    assert not (job_dir.parent / "result.json").exists()


def test_no_arguments_is_usage_error():
    proc = subprocess.run([sys.executable, "-m", "saga_trainer"], cwd=TRAINER_ROOT, capture_output=True, text=True)
    assert proc.returncode == 2 and "usage" in proc.stderr
