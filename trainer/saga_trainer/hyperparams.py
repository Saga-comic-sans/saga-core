"""Typed reading of hyperparameters: unknown keys are ignored, missing keys take defaults."""

from __future__ import annotations

import math
from typing import Any, Mapping

from saga_trainer.errors import InvalidInput


def get_int(h: Mapping[str, Any], key: str, default: int, lo: int, hi: int) -> int:
    v = h.get(key, default)
    if isinstance(v, float) and v.is_integer():
        v = int(v)
    if not isinstance(v, int) or isinstance(v, bool) or not lo <= v <= hi:
        raise InvalidInput(f"hyperparameter {key} must be an integer in [{lo}, {hi}]")
    return v


def get_float(h: Mapping[str, Any], key: str, default: float, lo: float, hi: float, *, lo_open: bool = False) -> float:
    v = h.get(key, default)
    if not isinstance(v, (int, float)) or isinstance(v, bool) or not math.isfinite(v):
        raise InvalidInput(f"hyperparameter {key} must be a number")
    v = float(v)
    if v > hi or v < lo or (lo_open and v == lo):
        raise InvalidInput(f"hyperparameter {key} must be in {'(' if lo_open else '['}{lo}, {hi}]")
    return v


def get_bool(h: Mapping[str, Any], key: str, default: bool) -> bool:
    v = h.get(key, default)
    if not isinstance(v, bool):
        raise InvalidInput(f"hyperparameter {key} must be true or false")
    return v


def get_choice(h: Mapping[str, Any], key: str, default: str, choices: tuple[str, ...]) -> str:
    v = h.get(key, default)
    if v not in choices:
        raise InvalidInput(f"hyperparameter {key} must be one of {list(choices)}")
    return v
