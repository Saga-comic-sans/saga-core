"""Deterministic synthetic data for the critical_risk task (docs/federated-learning.md, section 9).

Writes, under backend/internal/node/seed/fl/:
  node-a.csv, node-b.csv, node-c.csv  split,age,sex,department_id,heart_rate,systolic_bp,spo2,temperature,resp_rate,label
  network_test.csv                    age,sex,department_id,heart_rate,systolic_bp,spo2,temperature,resp_rate,label

Ground truth shared by all hospitals: p = sigmoid(BETA . f(x) + eps), the same BETA everywhere. Vitals come from
overlapping distributions conditioned on department, age and a hidden severity; the label is drawn from p.
Each hospital has a different patient mix (non-IID). The parameters below are frozen: the CSVs are committed
and the simulator's claims are checked against them.

Usage: python sim/generate.py [--out DIR]
"""

from __future__ import annotations

import argparse
import csv
from pathlib import Path

import numpy as np

REPO_ROOT = Path(__file__).resolve().parents[2]
DEFAULT_OUT = REPO_ROOT / "backend" / "internal" / "node" / "seed" / "fl"

DEPARTMENTS = ("cardiology", "emergency", "icu", "pediatrics", "maternity", "surgery", "oncology")

# Age (mean, sd, min, max) and hidden severity mean per department.
DEPT_AGE = {
    "cardiology": (66, 12, 18, 95),
    "emergency": (42, 20, 1, 95),
    "icu": (60, 16, 1, 95),
    "pediatrics": (7, 5, 0, 17),
    "maternity": (29, 6, 16, 46),
    "surgery": (52, 18, 1, 95),
    "oncology": (61, 14, 5, 95),
}
DEPT_SEVERITY = {
    "cardiology": 0.35,
    "emergency": 0.30,
    "icu": 0.90,
    "pediatrics": -0.20,
    "maternity": -0.30,
    "surgery": 0.10,
    "oncology": 0.40,
}

# Ground truth: logit = INTERCEPT + sum(BETA[k] * f_k(x)) + eps, eps ~ N(0, EPS_SD).
INTERCEPT = -3.4
BETA = {
    "age": 0.35,  # per 20 years over 50
    "tachycardia": 0.55,  # per 15 bpm over the age-normal heart rate
    "hypotension": 0.60,  # per 10 mmHg under 110
    "hypoxia": 0.75,  # per 2 points under 95% SpO2
    "temperature": 0.45,  # per 0.8 degree away from 37
    "tachypnoea": 0.45,  # per 4 breaths/min over 20
    "dept_icu": 0.90,
    "dept_oncology": 0.50,
    "dept_emergency": 0.30,
    "dept_cardiology": 0.20,
    "dept_surgery": 0.00,
    "dept_pediatrics": -0.20,
    "dept_maternity": -0.40,
}
EPS_SD = 0.9

# Hospital mixes (non-IID): rows, department weights, age shift, seed.
NODES = {
    "node-a": {
        "rows": 2000,
        "seed": 11,
        "age_shift": 5,
        "mix": {"cardiology": 0.36, "icu": 0.26, "oncology": 0.14, "emergency": 0.10, "surgery": 0.10,
                "maternity": 0.02, "pediatrics": 0.02},
    },
    "node-b": {
        "rows": 1200,
        "seed": 12,
        "age_shift": -2,
        "mix": {"pediatrics": 0.46, "maternity": 0.36, "emergency": 0.08, "surgery": 0.05, "cardiology": 0.03,
                "icu": 0.01, "oncology": 0.01},
    },
    "node-c": {
        "rows": 600,
        "seed": 13,
        "age_shift": 0,
        "mix": {"emergency": 0.48, "surgery": 0.34, "icu": 0.05, "cardiology": 0.05, "pediatrics": 0.03,
                "maternity": 0.03, "oncology": 0.02},
    },
}
NETWORK_TEST = {"rows": 1002, "seed": 99}  # one third from each hospital's mix
HOLDOUT_SHARE = 0.2

NODE_HEADER = ["split", "age", "sex", "department_id", "heart_rate", "systolic_bp", "spo2", "temperature",
               "resp_rate", "label"]
TEST_HEADER = NODE_HEADER[1:]


def normal_heart_rate(age: np.ndarray) -> np.ndarray:
    return 75.0 + np.maximum(0.0, 12.0 - age) * 3.5


def normal_systolic(age: np.ndarray) -> np.ndarray:
    return np.where(age < 12, 95.0 + 2.0 * age, 112.0 + 0.3 * np.maximum(age - 18.0, 0.0))


def sigmoid(z: np.ndarray) -> np.ndarray:
    return 1.0 / (1.0 + np.exp(-z))


def draw(rng: np.random.Generator, n: int, mix: dict[str, float], age_shift: float) -> dict[str, np.ndarray]:
    names = list(mix)
    weights = np.array([mix[d] for d in names], dtype=float)
    dept = np.array(names)[rng.choice(len(names), size=n, p=weights / weights.sum())]

    age = np.empty(n)
    severity = np.empty(n)
    for d in DEPARTMENTS:
        m = dept == d
        k = int(m.sum())
        if k == 0:
            continue
        mean, sd, lo, hi = DEPT_AGE[d]
        shift = age_shift if d not in ("pediatrics", "maternity") else 0
        age[m] = np.clip(rng.normal(mean + shift, sd, k), lo, hi)
        severity[m] = DEPT_SEVERITY[d] + rng.normal(0.0, 1.0, k)
    age = np.round(age)
    # Older patients are a little sicker on average.
    severity += 0.01 * (age - 50)

    sex = np.where(dept == "maternity", "F", np.where(rng.random(n) < 0.5, "F", "M"))
    hr = normal_heart_rate(age) + 11.0 * severity + rng.normal(0.0, 10.0, n)
    sbp = normal_systolic(age) - 9.0 * severity + rng.normal(0.0, 13.0, n)
    spo2 = 97.6 - 1.4 * severity + rng.normal(0.0, 1.6, n)
    temp = 36.95 + 0.35 * severity + rng.normal(0.0, 0.5, n)
    rr = 16.0 + np.where(age < 12, 6.0, 0.0) + 2.4 * severity + rng.normal(0.0, 2.6, n)

    hr = np.clip(np.round(hr), 35, 220)
    sbp = np.clip(np.round(sbp), 60, 230)
    spo2 = np.clip(np.round(spo2), 70, 100)
    temp = np.clip(np.round(temp, 1), 34.0, 42.0)
    rr = np.clip(np.round(rr), 6, 50)

    # Shared ground truth.
    f = {
        "age": (age - 50.0) / 20.0,
        "tachycardia": np.maximum(hr - normal_heart_rate(age) - 10.0, 0.0) / 15.0,
        "hypotension": np.maximum(110.0 - sbp, 0.0) / 10.0,
        "hypoxia": np.maximum(95.0 - spo2, 0.0) / 2.0,
        "temperature": np.abs(temp - 37.0) / 0.8,
        "tachypnoea": np.maximum(rr - 20.0 - np.where(age < 12, 6.0, 0.0), 0.0) / 4.0,
    }
    for d in DEPARTMENTS:
        f[f"dept_{d}"] = (dept == d).astype(float)
    logit = INTERCEPT + sum(BETA[k] * f[k] for k in BETA) + rng.normal(0.0, EPS_SD, n)
    label = (rng.random(n) < sigmoid(logit)).astype(int)

    return {"age": age, "sex": sex, "department_id": dept, "heart_rate": hr, "systolic_bp": sbp, "spo2": spo2,
            "temperature": temp, "resp_rate": rr, "label": label}


def to_rows(data: dict[str, np.ndarray]) -> list[list[str]]:
    rows = []
    for i in range(len(data["label"])):
        rows.append([
            str(int(data["age"][i])),
            str(data["sex"][i]),
            str(data["department_id"][i]),
            str(int(data["heart_rate"][i])),
            str(int(data["systolic_bp"][i])),
            str(int(data["spo2"][i])),
            f"{data['temperature'][i]:.1f}",
            str(int(data["resp_rate"][i])),
            str(int(data["label"][i])),
        ])
    return rows


def node_rows(name: str) -> list[list[str]]:
    spec = NODES[name]
    rng = np.random.default_rng(spec["seed"])
    rows = to_rows(draw(rng, spec["rows"], spec["mix"], spec["age_shift"]))
    n_holdout = int(round(len(rows) * HOLDOUT_SHARE))
    holdout = set(rng.permutation(len(rows))[:n_holdout].tolist())
    return [["holdout" if i in holdout else "train", *r] for i, r in enumerate(rows)]


def network_test_rows() -> list[list[str]]:
    rng = np.random.default_rng(NETWORK_TEST["seed"])
    per_node = NETWORK_TEST["rows"] // len(NODES)
    rows: list[list[str]] = []
    for spec in NODES.values():
        rows.extend(to_rows(draw(rng, per_node, spec["mix"], spec["age_shift"])))
    order = rng.permutation(len(rows))
    return [rows[i] for i in order]


def write_csv(path: Path, header: list[str], rows: list[list[str]]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    with open(path, "w", newline="", encoding="utf-8") as fh:
        w = csv.writer(fh, lineterminator="\n")
        w.writerow(header)
        w.writerows(rows)


def generate(out: Path) -> None:
    for name in NODES:
        rows = node_rows(name)
        write_csv(out / f"{name}.csv", NODE_HEADER, rows)
        pos = sum(int(r[-1]) for r in rows) / len(rows)
        print(f"{name}: {len(rows)} rows, {pos:.1%} positive")
    rows = network_test_rows()
    write_csv(out / "network_test.csv", TEST_HEADER, rows)
    pos = sum(int(r[-1]) for r in rows) / len(rows)
    print(f"network_test: {len(rows)} rows, {pos:.1%} positive")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--out", type=Path, default=DEFAULT_OUT)
    generate(parser.parse_args().out)


if __name__ == "__main__":
    main()
