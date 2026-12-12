"""Task registry and featurisation.

Go writes raw CSV rows; every feature transformation (imputation, one-hot encoding, fixed min-max scaling)
happens here, so Go and Python never disagree on what a feature means.
"""

from __future__ import annotations

import csv
import math
from dataclasses import dataclass
from pathlib import Path
from typing import Iterable, Mapping

import numpy as np

from saga_trainer.errors import InvalidInput

LABEL = "label"
ROW_ID = "row_id"


@dataclass(frozen=True)
class NumericFeature:
    name: str
    lo: float  # fixed min-max range, raw units
    hi: float
    default: float  # imputed when the cell is empty
    quantum: float  # random-forest threshold rounding step, raw units

    def scale(self, value: float) -> float:
        return min(1.0, max(0.0, (value - self.lo) / (self.hi - self.lo)))

    @property
    def scaled_quantum(self) -> float:
        return self.quantum / (self.hi - self.lo)


@dataclass(frozen=True)
class Task:
    task_id: str
    features: tuple[str, ...]
    numeric: tuple[NumericFeature, ...]
    departments: tuple[str, ...]
    raw_columns: tuple[str, ...]

    @property
    def n_features(self) -> int:
        return len(self.features)

    def numeric_by_name(self) -> dict[str, NumericFeature]:
        return {f.name: f for f in self.numeric}

    def feature_quantum(self, index: int) -> float | None:
        """The scaled threshold quantum of a feature, or None for a binary feature."""
        f = self.numeric_by_name().get(self.features[index])
        return None if f is None else f.scaled_quantum


_DEPARTMENTS = ("cardiology", "emergency", "icu", "pediatrics", "maternity", "surgery", "oncology")

_NUMERIC = (
    NumericFeature("age", 0.0, 100.0, 50.0, 5.0),
    NumericFeature("heart_rate", 30.0, 200.0, 80.0, 5.0),
    NumericFeature("systolic_bp", 60.0, 220.0, 120.0, 5.0),
    NumericFeature("spo2", 70.0, 100.0, 97.0, 1.0),
    NumericFeature("temperature", 34.0, 42.0, 37.0, 0.2),
    NumericFeature("resp_rate", 5.0, 45.0, 16.0, 2.0),
)

CRITICAL_RISK = Task(
    task_id="critical_risk",
    features=(
        "age",
        "sex_f",
        *(f"dept_{d}" for d in _DEPARTMENTS),
        "heart_rate",
        "systolic_bp",
        "spo2",
        "temperature",
        "resp_rate",
    ),
    numeric=_NUMERIC,
    departments=_DEPARTMENTS,
    raw_columns=(
        "age",
        "sex",
        "department_id",
        "heart_rate",
        "systolic_bp",
        "spo2",
        "temperature",
        "resp_rate",
    ),
)

TASKS: dict[str, Task] = {CRITICAL_RISK.task_id: CRITICAL_RISK}


def get_task(task_id: object) -> Task:
    if not isinstance(task_id, str) or task_id not in TASKS:
        raise InvalidInput(f"unknown task {task_id!r}")
    return TASKS[task_id]


@dataclass
class Dataset:
    X: np.ndarray  # (n, n_features), scaled to [0, 1]
    y: np.ndarray | None  # (n,) int labels, or None for prediction rows
    row_ids: list[str] | None  # prediction rows only

    @property
    def n(self) -> int:
        return int(self.X.shape[0])


def _parse_number(raw: str, column: str, line: int) -> float | None:
    text = raw.strip()
    if text == "":
        return None
    try:
        value = float(text)
    except ValueError:
        raise InvalidInput(f"line {line}: column {column!r} is not a number: {text[:32]!r}") from None
    if not math.isfinite(value):
        raise InvalidInput(f"line {line}: column {column!r} is not finite")
    return value


def featurise_row(task: Task, row: Mapping[str, str], line: int = 0) -> list[float]:
    """Turn one raw row into the task's feature vector (imputed, one-hot encoded, scaled, clipped)."""
    values: dict[str, float] = {}
    for f in task.numeric:
        v = _parse_number(row.get(f.name) or "", f.name, line)
        values[f.name] = f.scale(f.default if v is None else v)

    sex = (row.get("sex") or "").strip().upper()
    values["sex_f"] = 1.0 if sex == "F" else 0.0

    dept = (row.get("department_id") or "").strip().lower()
    for d in task.departments:
        values[f"dept_{d}"] = 1.0 if dept == d else 0.0

    return [values[name] for name in task.features]


def _parse_label(raw: str, line: int) -> int:
    text = (raw or "").strip()
    try:
        value = float(text)
    except ValueError:
        raise InvalidInput(f"line {line}: label must be 0 or 1, got {text[:32]!r}") from None
    if value not in (0.0, 1.0):
        raise InvalidInput(f"line {line}: label must be 0 or 1, got {text[:32]!r}")
    return int(value)


def rows_to_dataset(task: Task, rows: Iterable[Mapping[str, str]], *, labelled: bool) -> Dataset:
    """Featurise rows already read as dicts (header names as keys)."""
    X: list[list[float]] = []
    y: list[int] = []
    ids: list[str] = []
    for i, row in enumerate(rows):
        line = i + 2  # 1-based, after the header
        X.append(featurise_row(task, row, line))
        if labelled:
            y.append(_parse_label(row.get(LABEL) or "", line))
        else:
            row_id = row.get(ROW_ID)
            if row_id is None:
                raise InvalidInput(f"line {line}: missing row_id")
            ids.append(row_id)
    arr = np.asarray(X, dtype=np.float64).reshape(len(X), task.n_features)
    return Dataset(
        X=arr,
        y=np.asarray(y, dtype=np.int64) if labelled else None,
        row_ids=None if labelled else ids,
    )


def read_csv(task: Task, path: Path, *, labelled: bool) -> Dataset:
    """Read a train/holdout/test CSV (labelled) or a predict CSV (with row_id)."""
    required = set(task.raw_columns) | ({LABEL} if labelled else {ROW_ID})
    try:
        with open(path, newline="", encoding="utf-8-sig") as fh:
            reader = csv.DictReader(fh)
            header = reader.fieldnames
            if header is None:
                raise InvalidInput(f"{path.name}: empty CSV (no header)")
            missing = sorted(required - set(header))
            if missing:
                raise InvalidInput(f"{path.name}: missing columns {missing}")
            rows = list(reader)
    except UnicodeDecodeError:
        raise InvalidInput(f"{path.name}: not UTF-8 text") from None
    except csv.Error as exc:
        raise InvalidInput(f"{path.name}: malformed CSV: {exc}") from None
    for i, row in enumerate(rows):
        if None in row or any(v is None for v in row.values()):
            raise InvalidInput(f"{path.name}: line {i + 2} has the wrong number of cells")
    try:
        return rows_to_dataset(task, rows, labelled=labelled)
    except InvalidInput as exc:
        raise InvalidInput(f"{path.name}: {exc}") from None
