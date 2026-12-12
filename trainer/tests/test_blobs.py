import copy
import json

import pytest
from conftest import dataset

from saga_trainer import blobs, forest, mlp
from saga_trainer.errors import InvalidInput


@pytest.fixture
def mlp_blob(task):
    return mlp.train(task, dataset(60, 1), mlp.parse_params({"local_epochs": 1}))[0]


@pytest.fixture
def forest_blob(task):
    return forest.train(task, dataset(200, 1), forest.parse_params({"n_estimators": 2}), origin="a")[0]


def _invalid(task, blob, match=None):
    with pytest.raises(InvalidInput, match=match):
        blobs.validate_blob(blob, task)


def test_valid_blobs_pass(task, mlp_blob, forest_blob):
    blobs.validate_blob(mlp_blob, task)
    blobs.validate_blob(forest_blob, task)


@pytest.mark.parametrize("kind", ["mlp", "forest"])
def test_header_checks(task, kind, mlp_blob, forest_blob):
    blob = mlp_blob if kind == "mlp" else forest_blob
    for key, value in [("format", "saga.svm/v1"), ("task", "other"), ("features", ["age"]),
                       ("features", list(reversed(task.features)))]:
        bad = copy.deepcopy(blob)
        bad[key] = value
        _invalid(task, bad)


def test_mlp_shape_checks(task, mlp_blob):
    bad = copy.deepcopy(mlp_blob)
    bad["coefs"][0].pop()  # 13 input rows instead of 14
    _invalid(task, bad, "rows")
    bad = copy.deepcopy(mlp_blob)
    bad["intercepts"][1] = [0.0, 0.0]  # two outputs
    _invalid(task, bad)
    bad = copy.deepcopy(mlp_blob)
    bad["hidden_layers"] = [8]
    _invalid(task, bad)
    bad = copy.deepcopy(mlp_blob)
    bad["coefs"][1][0][0] = float("nan")
    _invalid(task, bad, "non-finite")
    bad = copy.deepcopy(mlp_blob)
    bad["coefs"][1][0][0] = "1.0"
    _invalid(task, bad)


def test_forest_shape_checks(task, forest_blob):
    tree = forest_blob["trees"][0]
    assert len(tree["children_left"]) > 1
    cases = [
        ("children_left", lambda t: t["children_left"].pop()),
        ("child index", lambda t: t["children_left"].__setitem__(0, 0)),  # cycle onto itself
        ("child index", lambda t: t["children_right"].__setitem__(0, 10_000)),
        ("feature", lambda t: t["feature"].__setitem__(0, 14)),
        ("value", lambda t: t["value"].__setitem__(0, [0.5])),
        ("value", lambda t: t["value"].__setitem__(0, [0.7, 0.7])),
        ("threshold", lambda t: t["threshold"].__setitem__(0, float("inf"))),
        ("weight", lambda t: t.__setitem__("weight", -1.0)),
    ]
    for _, mutate in cases:
        bad = copy.deepcopy(forest_blob)
        mutate(bad["trees"][0])
        _invalid(task, bad)


def test_load_rejects_nan_literal_and_oversized_files(task, tmp_path, mlp_blob):
    text = blobs.dumps(mlp_blob).replace(str(mlp_blob["intercepts"][1][0]), "NaN", 1)
    assert "NaN" in text
    (tmp_path / "nan.json").write_text(text)
    with pytest.raises(InvalidInput, match="non-finite"):
        blobs.load_blob(tmp_path / "nan.json", task)

    big = dict(mlp_blob, padding="x" * (blobs.MAX_BLOB_BYTES + 1))
    (tmp_path / "big.json").write_text(json.dumps(big))
    with pytest.raises(InvalidInput, match="byte limit"):
        blobs.load_blob(tmp_path / "big.json", task)

    (tmp_path / "ok.json").write_text(blobs.dumps(mlp_blob))
    assert blobs.load_blob(tmp_path / "ok.json", task) == mlp_blob
