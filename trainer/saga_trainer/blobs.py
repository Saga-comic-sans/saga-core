"""Model blobs: plain JSON only (never serialised Python objects), validated on every load."""

from __future__ import annotations

import json
import math
from pathlib import Path
from typing import Any

from saga_trainer import TRAINER_VERSION
from saga_trainer.errors import InvalidInput, TrainingFailed
from saga_trainer.task import Task

MAX_BLOB_BYTES = 512 * 1024

MLP_FORMAT = "saga.mlp/v1"
FOREST_FORMAT = "saga.forest/v1"
FORMATS = {MLP_FORMAT: "mlp", FOREST_FORMAT: "random_forest"}

ACTIVATIONS = ("relu", "tanh", "logistic", "identity")
MAX_HIDDEN_LAYERS = 4
MAX_LAYER_WIDTH = 256

LEAF = -1  # child index of a leaf
LEAF_FEATURE = -2  # feature index of a leaf (scikit-learn's TREE_UNDEFINED)


def dumps(blob: dict[str, Any]) -> str:
    """Compact, NaN-free serialisation (the size limit is measured on this form)."""
    return json.dumps(blob, separators=(",", ":"), allow_nan=False)


def check_output_size(blob: dict[str, Any]) -> None:
    size = len(dumps(blob).encode("utf-8"))
    if size > MAX_BLOB_BYTES:
        raise TrainingFailed(f"model blob is {size} bytes, over the {MAX_BLOB_BYTES} byte limit")


def _reject_constant(name: str) -> Any:
    raise InvalidInput(f"model blob contains a non-finite number ({name})")


def load_blob(path: Path, task: Task) -> dict[str, Any]:
    """Read, size-check, parse and validate a model blob file."""
    try:
        size = path.stat().st_size
    except OSError as exc:
        raise InvalidInput(f"cannot read model blob {path.name}: {exc.strerror}") from None
    if size > MAX_BLOB_BYTES:
        raise InvalidInput(f"model blob {path.name} is {size} bytes, over the {MAX_BLOB_BYTES} byte limit")
    try:
        text = path.read_text(encoding="utf-8")
        blob = json.loads(text, parse_constant=_reject_constant)
    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise InvalidInput(f"model blob {path.name} is not valid JSON: {exc}") from None
    try:
        validate_blob(blob, task)
    except InvalidInput as exc:
        raise InvalidInput(f"model blob {path.name}: {exc}") from None
    return blob


def blob_kind(blob: dict[str, Any]) -> str:
    return FORMATS[blob["format"]]


def header(fmt: str, task: Task) -> dict[str, Any]:
    return {
        "format": fmt,
        "trainer_version": TRAINER_VERSION,
        "task": task.task_id,
        "features": list(task.features),
    }


# ---------------------------------------------------------------------------- validation helpers


def _is_number(v: Any) -> bool:
    return isinstance(v, (int, float)) and not isinstance(v, bool) and math.isfinite(v)


def _is_int(v: Any) -> bool:
    return isinstance(v, int) and not isinstance(v, bool)


def _number_list(v: Any, length: int | None, what: str) -> list[float]:
    if not isinstance(v, list):
        raise InvalidInput(f"{what} must be a list")
    if length is not None and len(v) != length:
        raise InvalidInput(f"{what} has length {len(v)}, expected {length}")
    for x in v:
        if not _is_number(x):
            raise InvalidInput(f"{what} contains a non-finite or non-numeric value")
    return v


def _int_list(v: Any, length: int, what: str) -> list[int]:
    if not isinstance(v, list) or len(v) != length:
        raise InvalidInput(f"{what} must be a list of length {length}")
    for x in v:
        if not _is_int(x):
            raise InvalidInput(f"{what} must contain integers")
    return v


def validate_blob(blob: Any, task: Task) -> None:
    if not isinstance(blob, dict):
        raise InvalidInput("model blob must be a JSON object")
    fmt = blob.get("format")
    if fmt not in FORMATS:
        raise InvalidInput(f"unknown model format {fmt!r}")
    if blob.get("task") != task.task_id:
        raise InvalidInput(f"model task {blob.get('task')!r} does not match {task.task_id!r}")
    if blob.get("features") != list(task.features):
        raise InvalidInput("model feature list does not match the task's features")
    if fmt == MLP_FORMAT:
        _validate_mlp(blob, task)
    else:
        _validate_forest(blob, task)


def _validate_mlp(blob: dict[str, Any], task: Task) -> None:
    hidden = blob.get("hidden_layers")
    if (
        not isinstance(hidden, list)
        or not 1 <= len(hidden) <= MAX_HIDDEN_LAYERS
        or not all(_is_int(h) and 1 <= h <= MAX_LAYER_WIDTH for h in hidden)
    ):
        raise InvalidInput("hidden_layers must be 1 to 4 positive layer widths (at most 256)")
    if blob.get("activation") not in ACTIVATIONS:
        raise InvalidInput(f"unknown activation {blob.get('activation')!r}")
    dims = [task.n_features, *hidden, 1]
    coefs, intercepts = blob.get("coefs"), blob.get("intercepts")
    n_layers = len(dims) - 1
    if not isinstance(coefs, list) or len(coefs) != n_layers:
        raise InvalidInput(f"coefs must hold {n_layers} weight matrices")
    if not isinstance(intercepts, list) or len(intercepts) != n_layers:
        raise InvalidInput(f"intercepts must hold {n_layers} bias vectors")
    for i in range(n_layers):
        fan_in, fan_out = dims[i], dims[i + 1]
        m = coefs[i]
        if not isinstance(m, list) or len(m) != fan_in:
            raise InvalidInput(f"coefs[{i}] must have {fan_in} rows")
        for r, row in enumerate(m):
            _number_list(row, fan_out, f"coefs[{i}][{r}]")
        _number_list(intercepts[i], fan_out, f"intercepts[{i}]")


def _validate_forest(blob: dict[str, Any], task: Task) -> None:
    trees = blob.get("trees")
    if not isinstance(trees, list) or not trees:
        raise InvalidInput("trees must be a non-empty list")
    total_weight = 0.0
    for t, tree in enumerate(trees):
        what = f"trees[{t}]"
        if not isinstance(tree, dict):
            raise InvalidInput(f"{what} must be an object")
        if not isinstance(tree.get("origin"), str):
            raise InvalidInput(f"{what}.origin must be a string")
        weight = tree.get("weight")
        if not _is_number(weight) or weight < 0:
            raise InvalidInput(f"{what}.weight must be a finite number >= 0")
        total_weight += weight
        left = tree.get("children_left")
        if not isinstance(left, list) or not left:
            raise InvalidInput(f"{what}.children_left must be a non-empty list")
        n = len(left)
        left = _int_list(left, n, f"{what}.children_left")
        right = _int_list(tree.get("children_right"), n, f"{what}.children_right")
        feature = _int_list(tree.get("feature"), n, f"{what}.feature")
        threshold = _number_list(tree.get("threshold"), n, f"{what}.threshold")
        value = tree.get("value")
        if not isinstance(value, list) or len(value) != n:
            raise InvalidInput(f"{what}.value must be a list of length {n}")
        del threshold  # numbers already checked
        for i in range(n):
            l, r, f = left[i], right[i], feature[i]
            if l == LEAF or r == LEAF:
                if not (l == LEAF and r == LEAF and f == LEAF_FEATURE):
                    raise InvalidInput(f"{what} node {i}: a leaf needs both children -1 and feature -2")
            else:
                # Children always come after their parent, so traversal terminates.
                if not (i < l < n and i < r < n):
                    raise InvalidInput(f"{what} node {i}: child index out of range")
                if not 0 <= f < task.n_features:
                    raise InvalidInput(f"{what} node {i}: feature index out of range")
            probs = _number_list(value[i], 2, f"{what}.value[{i}]")
            if min(probs) < 0 or abs(sum(probs) - 1.0) > 1e-3:
                raise InvalidInput(f"{what}.value[{i}] must be class probabilities")
    if total_weight <= 0:
        raise InvalidInput("tree weights must not all be zero")
