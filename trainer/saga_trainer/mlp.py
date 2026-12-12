"""Neural network (MLP) training with FedAvg aggregation.

Weights travel as plain JSON lists. Prediction uses our own NumPy forward pass, so a received blob never
becomes a scikit-learn object.
"""

from __future__ import annotations

import warnings
import zlib
from dataclasses import dataclass
from typing import Any, Mapping, Sequence

import numpy as np
from scipy.special import expit
from sklearn.neural_network import MLPClassifier

from saga_trainer import blobs, metrics
from saga_trainer.errors import InvalidInput, TrainingFailed
from saga_trainer.hyperparams import get_choice, get_float, get_int
from saga_trainer.task import Dataset, Task

DEFAULTS: dict[str, Any] = {
    "hidden_layers": [16],
    "activation": "relu",
    "learning_rate": 0.01,
    "batch_size": 32,
    "local_epochs": 5,
    "seed": 42,
    "clip_norm": 0.0,
    "noise_multiplier": 0.0,
}

Weights = tuple[list[np.ndarray], list[np.ndarray]]


@dataclass(frozen=True)
class MLPParams:
    hidden_layers: tuple[int, ...]
    activation: str
    learning_rate: float
    batch_size: int
    local_epochs: int
    seed: int
    clip_norm: float
    noise_multiplier: float


def parse_params(h: Mapping[str, Any], global_blob: Mapping[str, Any] | None = None) -> MLPParams:
    """Read MLP hyperparameters. With a global model, its architecture wins unless the job contradicts it."""
    hidden = h.get("hidden_layers", DEFAULTS["hidden_layers"])
    if (
        not isinstance(hidden, list)
        or not 1 <= len(hidden) <= blobs.MAX_HIDDEN_LAYERS
        or not all(isinstance(x, int) and not isinstance(x, bool) and 1 <= x <= blobs.MAX_LAYER_WIDTH for x in hidden)
    ):
        raise InvalidInput("hyperparameter hidden_layers must be 1 to 4 layer widths in [1, 256]")
    activation = get_choice(h, "activation", DEFAULTS["activation"], blobs.ACTIVATIONS)
    if global_blob is not None:
        if "hidden_layers" in h and list(hidden) != global_blob["hidden_layers"]:
            raise InvalidInput("hyperparameter hidden_layers does not match the global model")
        if "activation" in h and activation != global_blob["activation"]:
            raise InvalidInput("hyperparameter activation does not match the global model")
        hidden = global_blob["hidden_layers"]
        activation = global_blob["activation"]
    return MLPParams(
        hidden_layers=tuple(hidden),
        activation=activation,
        learning_rate=get_float(h, "learning_rate", DEFAULTS["learning_rate"], 0.0, 10.0, lo_open=True),
        batch_size=get_int(h, "batch_size", DEFAULTS["batch_size"], 1, 100_000),
        local_epochs=get_int(h, "local_epochs", DEFAULTS["local_epochs"], 1, 1000),
        seed=get_int(h, "seed", DEFAULTS["seed"], 0, 2**32 - 1),
        clip_norm=get_float(h, "clip_norm", DEFAULTS["clip_norm"], 0.0, 1e6),
        noise_multiplier=get_float(h, "noise_multiplier", DEFAULTS["noise_multiplier"], 0.0, 1e3),
    )


def initial_weights(task: Task, hidden_layers: Sequence[int], activation: str, seed: int) -> Weights:
    """Glorot-uniform initial weights (scikit-learn's scheme) from the seed alone, never from data.

    Every hospital with the same seed and architecture starts from exactly these weights.
    """
    rng = np.random.default_rng(seed)
    dims = [task.n_features, *hidden_layers, 1]
    factor = 2.0 if activation == "logistic" else 6.0
    coefs, intercepts = [], []
    for fan_in, fan_out in zip(dims[:-1], dims[1:]):
        bound = np.sqrt(factor / (fan_in + fan_out))
        coefs.append(rng.uniform(-bound, bound, (fan_in, fan_out)))
        intercepts.append(rng.uniform(-bound, bound, fan_out))
    return coefs, intercepts


def weights_from_blob(blob: Mapping[str, Any]) -> Weights:
    coefs = [np.asarray(c, dtype=np.float64) for c in blob["coefs"]]
    intercepts = [np.asarray(b, dtype=np.float64) for b in blob["intercepts"]]
    return coefs, intercepts


def to_blob(task: Task, hidden_layers: Sequence[int], activation: str, weights: Weights) -> dict[str, Any]:
    coefs, intercepts = weights
    blob = blobs.header(blobs.MLP_FORMAT, task)
    blob.update(
        {
            "hidden_layers": list(hidden_layers),
            "activation": activation,
            "coefs": [c.tolist() for c in coefs],
            "intercepts": [b.tolist() for b in intercepts],
        }
    )
    return blob


def _activate(name: str, z: np.ndarray) -> np.ndarray:
    if name == "relu":
        return np.maximum(z, 0.0)
    if name == "tanh":
        return np.tanh(z)
    if name == "logistic":
        return expit(z)
    return z  # identity


def forward(weights: Weights, activation: str, X: np.ndarray) -> np.ndarray:
    """P(label = 1) for each row: hidden layers use `activation`, the output unit is logistic."""
    coefs, intercepts = weights
    a = X
    for i, (w, b) in enumerate(zip(coefs, intercepts)):
        z = a @ w + b
        a = expit(z) if i == len(coefs) - 1 else _activate(activation, z)
    return a.reshape(-1)


def predict_proba(blob: Mapping[str, Any], X: np.ndarray) -> np.ndarray:
    return forward(weights_from_blob(blob), blob["activation"], X)


def _flat_norm(arrays: Sequence[np.ndarray]) -> float:
    return float(np.sqrt(sum(float(np.sum(a * a)) for a in arrays)))


def clip_and_noise(
    weights: Weights, start: Weights, clip_norm: float, noise_multiplier: float, seed: int, origin: str
) -> Weights:
    """Clip the update (w - w_global) to `clip_norm` (L2 over all parameters), then add Gaussian noise
    with sigma = noise_multiplier * clip_norm."""
    params = [*weights[0], *weights[1]]
    base = [*start[0], *start[1]]
    deltas = [p - g for p, g in zip(params, base)]
    norm = _flat_norm(deltas)
    if norm > clip_norm > 0:
        deltas = [d * (clip_norm / norm) for d in deltas]
    sigma = noise_multiplier * clip_norm
    if sigma > 0:
        rng = np.random.default_rng([seed, zlib.crc32(origin.encode("utf-8")), 1])
        deltas = [d + rng.normal(0.0, sigma, d.shape) for d in deltas]
    out = [g + d for g, d in zip(base, deltas)]
    k = len(weights[0])
    return out[:k], out[k:]


def train(
    task: Task,
    data: Dataset,
    params: MLPParams,
    global_blob: Mapping[str, Any] | None = None,
    origin: str = "",
) -> tuple[dict[str, Any], float]:
    """Train locally for `local_epochs` passes, starting from the global model or the seeded initial weights.

    Returns the model blob and the training log loss of the returned weights.
    """
    if data.n == 0:
        raise InvalidInput("the training set is empty")
    X, y = data.X, data.y
    assert y is not None
    if global_blob is not None:
        start = weights_from_blob(global_blob)
    else:
        start = initial_weights(task, params.hidden_layers, params.activation, params.seed)

    clf = MLPClassifier(
        hidden_layer_sizes=params.hidden_layers,
        activation=params.activation,
        learning_rate_init=params.learning_rate,
        batch_size=min(params.batch_size, data.n),
        random_state=params.seed,
        warm_start=True,
        shuffle=False,  # we shuffle ourselves, seeded, once per epoch
    )
    try:
        with warnings.catch_warnings():
            warnings.simplefilter("ignore")
            # Allocate the arrays, then overwrite them: the starting point never depends on the data.
            clf.partial_fit(X[: clf.batch_size], y[: clf.batch_size], classes=np.array([0, 1]))
            for i in range(len(start[0])):
                clf.coefs_[i][...] = start[0][i]
                clf.intercepts_[i][...] = start[1][i]
            if hasattr(clf, "_optimizer"):
                del clf._optimizer  # fresh optimiser state every round
            rng = np.random.default_rng(params.seed)
            for _ in range(params.local_epochs):
                perm = rng.permutation(data.n)
                clf.partial_fit(X[perm], y[perm])
    except (ValueError, ArithmeticError) as exc:
        raise TrainingFailed(f"MLP training failed: {exc}") from None

    weights: Weights = ([c.copy() for c in clf.coefs_], [b.copy() for b in clf.intercepts_])
    if params.clip_norm > 0 and global_blob is not None:
        weights = clip_and_noise(weights, start, params.clip_norm, params.noise_multiplier, params.seed, origin)
    if not all(np.all(np.isfinite(a)) for a in (*weights[0], *weights[1])):
        raise TrainingFailed("MLP training diverged (non-finite weights)")

    blob = to_blob(task, params.hidden_layers, params.activation, weights)
    blobs.check_output_size(blob)
    loss = metrics.log_loss(y, forward(weights, params.activation, X))
    return blob, float(loss if loss is not None else 0.0)


def aggregate(task: Task, updates: Sequence[Mapping[str, Any]], n_samples: Sequence[int]) -> dict[str, Any]:
    """FedAvg: w = sum_k n_k * w_k / sum_k n_k. Every update must have the same architecture."""
    if not updates:
        raise InvalidInput("no updates to aggregate")
    arch = (updates[0]["hidden_layers"], updates[0]["activation"])
    for u in updates[1:]:
        if (u["hidden_layers"], u["activation"]) != arch:
            raise InvalidInput("updates have different architectures; FedAvg needs identical shapes")
    total = float(sum(n_samples))
    all_weights = [weights_from_blob(u) for u in updates]
    n_layers = len(all_weights[0][0])
    coefs = [sum(n * w[0][i] for n, w in zip(n_samples, all_weights)) / total for i in range(n_layers)]
    intercepts = [sum(n * w[1][i] for n, w in zip(n_samples, all_weights)) / total for i in range(n_layers)]
    blob = to_blob(task, arch[0], arch[1], (coefs, intercepts))
    blobs.check_output_size(blob)
    return blob
