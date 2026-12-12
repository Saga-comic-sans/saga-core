from __future__ import annotations

import csv
import sys
from pathlib import Path

import numpy as np
import pytest

TRAINER_ROOT = Path(__file__).resolve().parents[1]
if str(TRAINER_ROOT) not in sys.path:
    sys.path.insert(0, str(TRAINER_ROOT))

from saga_trainer.task import CRITICAL_RISK, Dataset, rows_to_dataset  # noqa: E402

RAW_HEADER = ["age", "sex", "department_id", "heart_rate", "systolic_bp", "spo2", "temperature", "resp_rate"]
LABELLED_HEADER = [*RAW_HEADER, "label"]
PREDICT_HEADER = ["row_id", *RAW_HEADER]
DEPTS = ["cardiology", "emergency", "icu", "pediatrics", "maternity", "surgery", "oncology"]


def make_rows(n: int, seed: int, *, age_shift: float = 0.0) -> list[dict[str, str]]:
    """Small labelled rows where low SpO2 and high heart rate raise the risk; both classes present."""
    rng = np.random.default_rng(seed)
    rows = []
    for i in range(n):
        spo2 = int(np.clip(rng.normal(94, 4), 70, 100))
        hr = int(np.clip(rng.normal(90, 20), 40, 190))
        risk = (96 - spo2) / 4 + (hr - 90) / 20 + rng.normal(0, 0.7)
        label = 1 if risk > 0.8 else 0
        if i < 2:
            label = i  # make sure both classes appear
        rows.append(
            {
                "age": str(int(np.clip(rng.normal(50 + age_shift, 15), 0, 100))),
                "sex": "F" if rng.random() < 0.5 else "M",
                "department_id": DEPTS[int(rng.integers(len(DEPTS)))],
                "heart_rate": str(hr),
                "systolic_bp": str(int(rng.normal(120, 15))),
                "spo2": str(spo2),
                "temperature": f"{rng.normal(37, 0.6):.1f}",
                "resp_rate": str(int(rng.normal(17, 3))),
                "label": str(label),
            }
        )
    return rows


def write_rows(path: Path, header: list[str], rows: list[dict[str, str]]) -> Path:
    with open(path, "w", newline="", encoding="utf-8") as fh:
        w = csv.DictWriter(fh, fieldnames=header, extrasaction="ignore", lineterminator="\n")
        w.writeheader()
        w.writerows(rows)
    return path


def dataset(n: int, seed: int, **kw) -> Dataset:
    return rows_to_dataset(CRITICAL_RISK, make_rows(n, seed, **kw), labelled=True)


@pytest.fixture
def task():
    return CRITICAL_RISK
