"""In-process simulation of the federated protocol on the synthetic hospitals.

For each hospital it trains a local-only model and compares it with the federated model (MLP: FedAvg over
ROUNDS rounds with all hospitals; random forest: one ensemble merge), both evaluated on network_test.csv.
It calls the same functions the CLI uses, and round-trips every blob through JSON validation as the real
exchange does.

Exits non-zero unless, for every hospital and both model kinds, the federated AUC is at least the local AUC,
and node-c gains at least MIN_NODE_C_GAIN.

Usage: python sim/simulate.py [--data DIR]
"""

from __future__ import annotations

import argparse
import csv
import json
import sys
from pathlib import Path
from typing import Any

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from saga_trainer import blobs, forest, metrics, mlp  # noqa: E402
from saga_trainer.cli import predict_scores  # noqa: E402
from saga_trainer.task import CRITICAL_RISK, Dataset, read_csv, rows_to_dataset  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]
DEFAULT_DATA = REPO_ROOT / "backend" / "internal" / "node" / "seed" / "fl"
NODES = ("node-a", "node-b", "node-c")
ROUNDS = 10
MIN_NODE_C_GAIN = 0.03
TASK = CRITICAL_RISK


def roundtrip(blob: dict[str, Any]) -> dict[str, Any]:
    """Serialise and re-validate, as a blob received from another hospital would be."""
    text = blobs.dumps(blob)
    assert len(text.encode()) <= blobs.MAX_BLOB_BYTES, "blob over the size limit"
    loaded = json.loads(text)
    blobs.validate_blob(loaded, TASK)
    return loaded


def load_node(path: Path) -> tuple[Dataset, Dataset]:
    with open(path, newline="", encoding="utf-8") as fh:
        rows = list(csv.DictReader(fh))
    train = rows_to_dataset(TASK, [r for r in rows if r["split"] == "train"], labelled=True)
    holdout = rows_to_dataset(TASK, [r for r in rows if r["split"] == "holdout"], labelled=True)
    return train, holdout


def auc(blob: dict[str, Any], data: Dataset) -> float:
    value = metrics.auc(data.y, predict_scores(blob, data.X))
    assert value is not None
    return value


def main() -> int:
    parser = argparse.ArgumentParser(description="Simulate federated training on the synthetic hospitals.")
    parser.add_argument("--data", type=Path, default=DEFAULT_DATA)
    data_dir = parser.parse_args().data

    nodes = {name: load_node(data_dir / f"{name}.csv") for name in NODES}
    test = read_csv(TASK, data_dir / "network_test.csv", labelled=True)
    n_samples = [nodes[name][0].n for name in NODES]

    mlp_params = mlp.parse_params({})
    local_mlp_params = mlp.parse_params({"local_epochs": mlp_params.local_epochs * ROUNDS})
    forest_params = forest.parse_params({})

    local: dict[tuple[str, str], dict[str, Any]] = {}
    for name in NODES:
        train, _ = nodes[name]
        local[(name, "mlp")] = roundtrip(mlp.train(TASK, train, local_mlp_params, None, origin=name)[0])
        local[(name, "random_forest")] = roundtrip(forest.train(TASK, train, forest_params, origin=name)[0])

    global_mlp = None
    for _ in range(ROUNDS):
        updates = [
            roundtrip(mlp.train(TASK, nodes[name][0], mlp_params, global_mlp, origin=name)[0]) for name in NODES
        ]
        global_mlp = roundtrip(mlp.aggregate(TASK, updates, n_samples))
    assert global_mlp is not None
    federated = {
        "mlp": global_mlp,
        "random_forest": roundtrip(
            forest.aggregate(
                TASK, [local[(n, "random_forest")] for n in NODES], n_samples, forest_params.max_total_trees
            )
        ),
    }

    print(f"network test set: {test.n} rows, {int(test.y.sum())} positive")
    print(f"{'node':<8} {'model':<14} {'n_train':>7} {'own holdout':>11} {'local AUC':>9} {'fed AUC':>8} {'gain':>7}")
    failures = []
    for kind in ("mlp", "random_forest"):
        fed_auc = auc(federated[kind], test)
        for name, n in zip(NODES, n_samples):
            own = auc(local[(name, kind)], nodes[name][1])
            loc = auc(local[(name, kind)], test)
            gain = fed_auc - loc
            print(f"{name:<8} {kind:<14} {n:>7} {own:>11.3f} {loc:>9.3f} {fed_auc:>8.3f} {gain:>+7.3f}")
            if gain < 0:
                failures.append(f"{name}/{kind}: federated AUC {fed_auc:.3f} < local {loc:.3f}")
            if name == "node-c" and gain < MIN_NODE_C_GAIN:
                failures.append(f"{name}/{kind}: gain {gain:+.3f} < {MIN_NODE_C_GAIN}")
    if failures:
        print("FAIL:\n  " + "\n  ".join(failures))
        return 1
    print("OK: the federated model beats every local model on the network test set")
    return 0


if __name__ == "__main__":
    sys.exit(main())
