"""Evaluation metrics. AUC is None when the set holds a single class (undefined)."""

from __future__ import annotations

import numpy as np
from sklearn.metrics import f1_score, roc_auc_score

THRESHOLD = 0.5
_EPS = 1e-7


def auc(y: np.ndarray, scores: np.ndarray) -> float | None:
    if y.size == 0 or np.unique(y).size < 2:
        return None
    return float(roc_auc_score(y, scores))


def accuracy(y: np.ndarray, scores: np.ndarray) -> float | None:
    if y.size == 0:
        return None
    return float(np.mean((scores >= THRESHOLD).astype(np.int64) == y))


def f1(y: np.ndarray, scores: np.ndarray) -> float | None:
    if y.size == 0:
        return None
    return float(f1_score(y, (scores >= THRESHOLD).astype(np.int64), labels=[0, 1], zero_division=0))


def log_loss(y: np.ndarray, scores: np.ndarray) -> float | None:
    if y.size == 0:
        return None
    p = np.clip(scores, _EPS, 1 - _EPS)
    return float(-np.mean(y * np.log(p) + (1 - y) * np.log(1 - p)))
