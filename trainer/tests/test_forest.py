import numpy as np
import pytest
from conftest import dataset

from saga_trainer import blobs, forest
from saga_trainer.errors import InvalidInput


def _train(task, seed, origin, n_estimators=5, n=300):
    params = forest.parse_params({"n_estimators": n_estimators, "seed": seed})
    blob, _ = forest.train(task, dataset(n, seed), params, origin=origin)
    return blob


def test_min_samples_leaf_is_at_least_ten():
    assert forest.parse_params({"min_samples_leaf": 2}).min_samples_leaf == 10
    assert forest.parse_params({"min_samples_leaf": 25}).min_samples_leaf == 25
    assert forest.parse_params({}).n_estimators == 20


def test_threshold_rounding(task):
    age = task.features.index("age")
    hr = task.features.index("heart_rate")
    temp = task.features.index("temperature")
    icu = task.features.index("dept_icu")
    assert forest.round_threshold(task, age, 0.4321) == pytest.approx(0.45)  # age 43.2 -> 45
    assert forest.round_threshold(task, hr, (112.5 - 30) / 170) == pytest.approx((115 - 30) / 170, abs=1e-6)
    assert forest.round_threshold(task, temp, (37.53 - 34) / 8) == pytest.approx((37.6 - 34) / 8, abs=1e-6)
    assert forest.round_threshold(task, icu, 0.37) == 0.5


def test_exported_trees_follow_the_privacy_rules(task):
    blob = _train(task, 1, "node-a")
    blobs.validate_blob(blob, task)
    for tree in blob["trees"]:
        assert tree["origin"] == "node-a" and tree["weight"] == 1.0
        for f, t in zip(tree["feature"], tree["threshold"]):
            if f == -2:
                continue
            q = task.feature_quantum(f)
            if q is None:
                assert t == 0.5
            else:
                k = t / q
                assert abs(k - round(k)) < 1e-4, (task.features[f], t)
        for p in tree["value"]:
            assert sum(p) == pytest.approx(1.0, abs=1e-3)


def test_merge_keeps_all_trees_with_sample_share_weights(task):
    updates = [_train(task, s, f"node-{c}") for s, c in zip((1, 2, 3), "abc")]
    n = [1600, 960, 480]
    merged = forest.aggregate(task, updates, n, max_total_trees=100)
    assert len(merged["trees"]) == 3 * 5
    total = sum(n)
    for origin, n_k in zip(("node-a", "node-b", "node-c"), n):
        ws = [t["weight"] for t in merged["trees"] if t["origin"] == origin]
        assert len(ws) == 5
        assert sum(ws) == pytest.approx(n_k / total)
    assert sum(t["weight"] for t in merged["trees"]) == pytest.approx(1.0)
    blobs.validate_blob(merged, task)


def test_merge_cap_keeps_the_first_trees_of_each_origin(task):
    updates = [_train(task, s, f"node-{c}") for s, c in zip((1, 2, 3), "abc")]
    n = [100, 100, 200]
    merged = forest.aggregate(task, updates, n, max_total_trees=10)
    assert len(merged["trees"]) == 10
    counts = {o: sum(t["origin"] == o for t in merged["trees"]) for o in ("node-a", "node-b", "node-c")}
    assert counts == {"node-a": 4, "node-b": 3, "node-c": 3}
    kept_a = [t for t in merged["trees"] if t["origin"] == "node-a"]
    assert [t["children_left"] for t in kept_a] == [t["children_left"] for t in updates[0]["trees"][:4]]
    # shares still follow samples after the cap
    assert sum(t["weight"] for t in merged["trees"] if t["origin"] == "node-c") == pytest.approx(0.5)
    with pytest.raises(InvalidInput):
        forest.aggregate(task, updates, n, max_total_trees=2)


def test_allocate_is_proportional_and_deterministic():
    assert forest.allocate([20, 20, 20], 100) == [20, 20, 20]
    assert forest.allocate([60, 30, 30], 60) == [30, 15, 15]
    assert sum(forest.allocate([7, 50, 3], 20)) == 20
    assert forest.allocate([7, 50, 3], 20) == forest.allocate([7, 50, 3], 20)


def test_prediction_walks_the_json_tree(task):
    blob = blobs.header(blobs.FOREST_FORMAT, task)
    spo2 = task.features.index("spo2")
    leaf = {"children_left": [-1], "children_right": [-1], "feature": [-2], "threshold": [-2.0],
            "value": [[0.5, 0.5]]}
    split = {"children_left": [1, -1, -1], "children_right": [2, -1, -1], "feature": [spo2, -2, -2],
             "threshold": [0.5, -2.0, -2.0], "value": [[0.5, 0.5], [0.2, 0.8], [0.9, 0.1]]}
    blob["trees"] = [{"origin": "a", "weight": 3.0, **split}, {"origin": "b", "weight": 1.0, **leaf}]
    blobs.validate_blob(blob, task)
    X = np.zeros((2, 14))
    X[1, spo2] = 0.9
    p = forest.predict_proba(blob, X)
    assert p == pytest.approx([(3 * 0.8 + 0.5) / 4, (3 * 0.1 + 0.5) / 4])


def test_single_class_training_data_still_exports_two_class_values(task):
    data = dataset(50, 9)
    data.y[:] = 0
    blob, _ = forest.train(task, data, forest.parse_params({"n_estimators": 2}), origin="x")
    blobs.validate_blob(blob, task)
    assert all(p[1] == 0 for t in blob["trees"] for p in t["value"])
