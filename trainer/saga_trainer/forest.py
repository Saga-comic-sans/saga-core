"""Random forest training with ensemble merge.

Trees are exported as plain arrays with privacy rules applied (min_samples_leaf >= 10, thresholds rounded
to the feature's quantum). Prediction walks the JSON arrays with NumPy; scikit-learn objects are never
rebuilt from a blob.
"""

from __future__ import annotations

import warnings
from dataclasses import dataclass
from typing import Any, Mapping, Sequence

import numpy as np
from sklearn.ensemble import RandomForestClassifier

from saga_trainer import blobs, metrics
from saga_trainer.errors import InvalidInput, TrainingFailed
from saga_trainer.hyperparams import get_bool, get_int
from saga_trainer.task import Dataset, Task

MIN_SAMPLES_LEAF = 10
BINARY_THRESHOLD = 0.5
THRESHOLD_DECIMALS = 6
VALUE_DECIMALS = 4

DEFAULTS: dict[str, Any] = {
    "n_estimators": 20,
    "max_depth": 6,
    "min_samples_leaf": MIN_SAMPLES_LEAF,
    "seed": 42,
    "bootstrap": True,
    "max_total_trees": 100,
}


@dataclass(frozen=True)
class ForestParams:
    n_estimators: int
    max_depth: int
    min_samples_leaf: int
    seed: int
    bootstrap: bool
    max_total_trees: int


def parse_params(h: Mapping[str, Any]) -> ForestParams:
    return ForestParams(
        n_estimators=get_int(h, "n_estimators", DEFAULTS["n_estimators"], 1, 500),
        max_depth=get_int(h, "max_depth", DEFAULTS["max_depth"], 1, 20),
        # Privacy rule: every leaf summarises at least 10 patients, whatever the job asks for.
        min_samples_leaf=max(MIN_SAMPLES_LEAF, get_int(h, "min_samples_leaf", MIN_SAMPLES_LEAF, 1, 1_000_000)),
        seed=get_int(h, "seed", DEFAULTS["seed"], 0, 2**32 - 1),
        bootstrap=get_bool(h, "bootstrap", DEFAULTS["bootstrap"]),
        max_total_trees=get_int(h, "max_total_trees", DEFAULTS["max_total_trees"], 1, 10_000),
    )


def round_threshold(task: Task, feature: int, threshold: float) -> float:
    """Round a split threshold (scaled space) to the feature's quantum; binary features split at 0.5."""
    q = task.feature_quantum(feature)
    if q is None:
        return BINARY_THRESHOLD
    return round(round(threshold / q) * q, THRESHOLD_DECIMALS)


def export_tree(task: Task, estimator: Any, classes: np.ndarray, origin: str) -> dict[str, Any]:
    t = estimator.tree_
    n = int(t.node_count)
    left = t.children_left.astype(int)
    right = t.children_right.astype(int)
    feature = t.feature.astype(int)
    raw = np.asarray(t.value)[:, 0, :]
    counts = np.zeros((n, 2))
    for j, c in enumerate(classes):
        counts[:, int(c)] = raw[:, j]
    sums = counts.sum(axis=1, keepdims=True)
    probs = np.divide(counts, sums, out=np.full_like(counts, 0.5), where=sums > 0)

    out_feature, out_threshold, out_value = [], [], []
    for i in range(n):
        if left[i] == blobs.LEAF:
            out_feature.append(blobs.LEAF_FEATURE)
            out_threshold.append(-2.0)
        else:
            out_feature.append(int(feature[i]))
            out_threshold.append(round_threshold(task, int(feature[i]), float(t.threshold[i])))
        p1 = round(float(probs[i, 1]), VALUE_DECIMALS)
        out_value.append([round(1.0 - p1, VALUE_DECIMALS), p1])
    return {
        "origin": origin,
        "weight": 1.0,
        "children_left": [int(v) for v in left],
        "children_right": [int(v) for v in right],
        "feature": out_feature,
        "threshold": out_threshold,
        "value": out_value,
    }


def train(task: Task, data: Dataset, params: ForestParams, origin: str = "") -> tuple[dict[str, Any], float]:
    """Fit a random forest and export its trees. Returns the blob and the training log loss."""
    if data.n == 0:
        raise InvalidInput("the training set is empty")
    assert data.y is not None
    clf = RandomForestClassifier(
        n_estimators=params.n_estimators,
        max_depth=params.max_depth,
        min_samples_leaf=params.min_samples_leaf,
        bootstrap=params.bootstrap,
        random_state=params.seed,
        n_jobs=1,
    )
    try:
        with warnings.catch_warnings():
            warnings.simplefilter("ignore")
            clf.fit(data.X, data.y)
    except (ValueError, ArithmeticError) as exc:
        raise TrainingFailed(f"random forest training failed: {exc}") from None

    blob = blobs.header(blobs.FOREST_FORMAT, task)
    blob["trees"] = [export_tree(task, est, clf.classes_, origin) for est in clf.estimators_]
    blobs.check_output_size(blob)
    loss = metrics.log_loss(data.y, predict_proba(blob, data.X))
    return blob, float(loss if loss is not None else 0.0)


def _tree_proba(tree: Mapping[str, Any], X: np.ndarray) -> np.ndarray:
    left = np.asarray(tree["children_left"], dtype=np.int64)
    right = np.asarray(tree["children_right"], dtype=np.int64)
    feature = np.asarray(tree["feature"], dtype=np.int64)
    threshold = np.asarray(tree["threshold"], dtype=np.float64)
    value = np.asarray(tree["value"], dtype=np.float64)
    node = np.zeros(X.shape[0], dtype=np.int64)
    # Validation guarantees children have larger indices than their parent, so this terminates.
    while True:
        active = np.nonzero(feature[node] >= 0)[0]
        if active.size == 0:
            break
        cur = node[active]
        go_left = X[active, feature[cur]] <= threshold[cur]
        node[active] = np.where(go_left, left[cur], right[cur])
    return value[node, 1]


def predict_proba(blob: Mapping[str, Any], X: np.ndarray) -> np.ndarray:
    """Weighted mean of the trees' leaf probabilities for class 1."""
    total = np.zeros(X.shape[0])
    weight_sum = 0.0
    for tree in blob["trees"]:
        w = float(tree["weight"])
        if w > 0:
            total += w * _tree_proba(tree, X)
            weight_sum += w
    return total / weight_sum


def allocate(tree_counts: Sequence[int], cap: int) -> list[int]:
    """How many trees to keep from each contributor so the total is at most `cap`.

    Proportional to each contributor's tree count (largest remainder, ties broken by order), at least one
    tree per contributor. Deterministic.
    """
    total = sum(tree_counts)
    if total <= cap:
        return list(tree_counts)
    k = len(tree_counts)
    if cap < k:
        raise InvalidInput(f"max_total_trees ({cap}) is smaller than the number of contributors ({k})")
    extra = [c - 1 for c in tree_counts]
    budget = cap - k
    extra_total = sum(extra)
    exact = [budget * e / extra_total for e in extra]
    quota = [int(np.floor(x)) for x in exact]
    left = budget - sum(quota)
    order = sorted(range(k), key=lambda i: (-(exact[i] - quota[i]), i))
    for i in order[:left]:
        quota[i] += 1
    return [1 + q for q in quota]


def aggregate(
    task: Task, updates: Sequence[Mapping[str, Any]], n_samples: Sequence[int], max_total_trees: int
) -> dict[str, Any]:
    """Merge every contributor's trees. Each contributor's total weight equals its share of samples."""
    if not updates:
        raise InvalidInput("no updates to aggregate")
    keep = allocate([len(u["trees"]) for u in updates], max_total_trees)
    total = float(sum(n_samples))
    merged: list[dict[str, Any]] = []
    for update, n_k, keep_k in zip(updates, n_samples, keep):
        weight = n_k / total / keep_k
        for tree in update["trees"][:keep_k]:
            merged.append({**tree, "weight": weight})
    blob = blobs.header(blobs.FOREST_FORMAT, task)
    blob["trees"] = merged
    blobs.check_output_size(blob)
    return blob
