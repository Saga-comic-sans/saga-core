import numpy as np
import pytest
from conftest import dataset

from saga_trainer import mlp
from saga_trainer.errors import InvalidInput


def _flat(blob):
    coefs, intercepts = mlp.weights_from_blob(blob)
    return np.concatenate([a.ravel() for a in (*coefs, *intercepts)])


def _constant_blob(task, value, hidden=(4,)):
    coefs, intercepts = mlp.initial_weights(task, hidden, "relu", 0)
    coefs = [np.full_like(c, value) for c in coefs]
    intercepts = [np.full_like(b, value) for b in intercepts]
    return mlp.to_blob(task, hidden, "relu", (coefs, intercepts))


def test_fedavg_of_identical_models_is_the_same_model(task):
    blob, _ = mlp.train(task, dataset(80, 1), mlp.parse_params({"local_epochs": 1}))
    out = mlp.aggregate(task, [blob, blob, blob], [10, 200, 3])
    assert np.allclose(_flat(out), _flat(blob), rtol=0, atol=1e-12)


def test_fedavg_is_weighted_by_n_samples(task):
    a = _constant_blob(task, 1.0)
    b = _constant_blob(task, 3.0)
    out = mlp.aggregate(task, [a, b], [100, 300])
    # (100 * 1 + 300 * 3) / 400 = 2.5
    assert np.allclose(_flat(out), 2.5)
    out = mlp.aggregate(task, [a, b], [1, 1])
    assert np.allclose(_flat(out), 2.0)


def test_fedavg_rejects_different_shapes(task):
    with pytest.raises(InvalidInput):
        mlp.aggregate(task, [_constant_blob(task, 1.0, (4,)), _constant_blob(task, 1.0, (5,))], [1, 1])


def test_initial_weights_do_not_depend_on_the_data(task):
    # A vanishing learning rate leaves the weights at their starting point: they must match across hospitals
    # with different data, and match the seeded initialisation exactly (up to the tiny steps taken).
    params = mlp.parse_params({"learning_rate": 1e-12, "local_epochs": 1, "seed": 7})
    a, _ = mlp.train(task, dataset(64, 1), params)
    b, _ = mlp.train(task, dataset(300, 2, age_shift=20), params)
    init = mlp.initial_weights(task, params.hidden_layers, params.activation, params.seed)
    init_flat = np.concatenate([x.ravel() for x in (*init[0], *init[1])])
    assert np.allclose(_flat(a), _flat(b), atol=1e-9)
    assert np.allclose(_flat(a), init_flat, atol=1e-9)
    # and a different seed gives different weights
    other = mlp.initial_weights(task, params.hidden_layers, params.activation, 8)
    assert not np.allclose(init[0][0], other[0][0])


def test_training_is_deterministic(task):
    params = mlp.parse_params({"local_epochs": 2})
    a, la = mlp.train(task, dataset(120, 3), params)
    b, lb = mlp.train(task, dataset(120, 3), params)
    assert a == b and la == lb


def test_training_starts_from_the_global_model(task):
    params = mlp.parse_params({"learning_rate": 1e-12, "local_epochs": 1})
    start = _constant_blob(task, 0.1, (16,))
    out, _ = mlp.train(task, dataset(64, 1), params, start)
    assert np.allclose(_flat(out), _flat(start), atol=1e-9)


def test_update_clipping_and_noise(task):
    data = dataset(200, 4)
    start, _ = mlp.train(task, data, mlp.parse_params({"local_epochs": 1}))
    clipped, _ = mlp.train(task, data, mlp.parse_params({"local_epochs": 3, "clip_norm": 0.05}), start)
    assert np.linalg.norm(_flat(clipped) - _flat(start)) == pytest.approx(0.05, rel=1e-6)

    noisy_params = mlp.parse_params({"local_epochs": 3, "clip_norm": 0.05, "noise_multiplier": 1.0})
    noisy, _ = mlp.train(task, data, noisy_params, start, origin="node-a")
    again, _ = mlp.train(task, data, noisy_params, start, origin="node-a")
    assert not np.allclose(_flat(noisy), _flat(clipped))
    assert noisy == again  # seeded


def test_architecture_comes_from_the_global_model(task):
    start = _constant_blob(task, 0.1, (8, 4))
    assert mlp.parse_params({}, start).hidden_layers == (8, 4)
    with pytest.raises(InvalidInput):
        mlp.parse_params({"hidden_layers": [16]}, start)


def test_forward_matches_sklearn_shape(task):
    data = dataset(100, 5)
    blob, loss = mlp.train(task, data, mlp.parse_params({"local_epochs": 3}))
    p = mlp.predict_proba(blob, data.X)
    assert p.shape == (100,) and np.all((p >= 0) & (p <= 1))
    assert loss > 0
