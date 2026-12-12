import numpy as np
import pytest
from conftest import LABELLED_HEADER, write_rows

from saga_trainer.errors import InvalidInput
from saga_trainer.task import featurise_row, read_csv


def test_feature_order_and_scaling(task):
    row = {
        "age": "50", "sex": "F", "department_id": "icu", "heart_rate": "115", "systolic_bp": "140",
        "spo2": "85", "temperature": "38.0", "resp_rate": "25",
    }
    x = featurise_row(task, row)
    assert task.features == (
        "age", "sex_f", "dept_cardiology", "dept_emergency", "dept_icu", "dept_pediatrics", "dept_maternity",
        "dept_surgery", "dept_oncology", "heart_rate", "systolic_bp", "spo2", "temperature", "resp_rate",
    )
    assert x == pytest.approx([0.5, 1, 0, 0, 1, 0, 0, 0, 0, 0.5, 0.5, 0.5, 0.5, 0.5])


def test_empty_cells_are_imputed_with_task_defaults(task):
    row = {"age": "", "sex": "M", "department_id": "cardiology", "heart_rate": "", "systolic_bp": " ",
           "spo2": "", "temperature": "", "resp_rate": ""}
    x = featurise_row(task, row)
    expected = {
        "age": 50 / 100, "heart_rate": (80 - 30) / 170, "systolic_bp": (120 - 60) / 160,
        "spo2": (97 - 70) / 30, "temperature": (37 - 34) / 8, "resp_rate": (16 - 5) / 40,
    }
    for name, value in expected.items():
        assert x[task.features.index(name)] == pytest.approx(value)
    assert x[task.features.index("sex_f")] == 0
    assert x[task.features.index("dept_cardiology")] == 1


def test_unknown_department_is_all_zeros_and_values_are_clipped(task):
    row = {"age": "130", "sex": "F", "department_id": "radiology", "heart_rate": "250", "systolic_bp": "10",
           "spo2": "99", "temperature": "37", "resp_rate": "16"}
    x = featurise_row(task, row)
    assert all(v == 0 for v in x[2:9])
    assert x[0] == 1.0 and x[9] == 1.0 and x[10] == 0.0


def test_non_numeric_cell_is_invalid(task):
    with pytest.raises(InvalidInput):
        featurise_row(task, {"age": "old"})
    with pytest.raises(InvalidInput):
        featurise_row(task, {"heart_rate": "nan"})


def test_read_csv_checks_header_and_labels(task, tmp_path):
    p = tmp_path / "bad.csv"
    p.write_text("age,sex\n50,F\n")
    with pytest.raises(InvalidInput, match="missing columns"):
        read_csv(task, p, labelled=True)

    rows = [{"age": "40", "sex": "F", "department_id": "icu", "heart_rate": "", "systolic_bp": "",
             "spo2": "", "temperature": "", "resp_rate": "", "label": "2"}]
    write_rows(tmp_path / "label.csv", LABELLED_HEADER, rows)
    with pytest.raises(InvalidInput, match="label"):
        read_csv(task, tmp_path / "label.csv", labelled=True)

    rows[0]["label"] = "1"
    write_rows(tmp_path / "ok.csv", LABELLED_HEADER, rows)
    data = read_csv(task, tmp_path / "ok.csv", labelled=True)
    assert data.X.shape == (1, 14)
    assert np.array_equal(data.y, [1])
