# saga trainer

The Python side of federated learning between hospitals (design: [docs/federated-learning.md](../docs/federated-learning.md)).
The Go node runs one container per job; the container reads `job.json`, trains or aggregates a model on the
rows in the job folder, and writes `result.json` next to it. It has no network and a read-only filesystem.

```sh
python -m saga_trainer /jobs/<job_id>/job.json
```

| Command | Inputs (paths relative to the job folder) | Result |
|---|---|---|
| `info` | none | trainer version, tasks, model kinds |
| `train` | `train`, `holdout` (CSV), optional `model` (global MLP blob), optional `test` | `model`, `n_samples`, `metrics` |
| `aggregate` | `updates` (`[{file, n_samples}]`), optional `model` | `model`, `n_contributors`, `n_samples_total` |
| `evaluate` | `model`, `holdout`, optional `test` | `metrics` (`auc`, `accuracy`, `f1`, `n`, `test_auc`) |
| `predict` | `model`, `predict` (CSV with `row_id`) | `predictions` (`row_id`, `score`) |

Exit codes: `0` ok, `2` invalid input (including a model blob that fails validation), `3` training failed,
`1` unexpected. On failure `result.json` holds `{"ok": false, "error": "..."}` when it can be written.

Models are plain JSON (`saga.mlp/v1`, `saga.forest/v1`, at most 512 KiB), validated on every load and evaluated
with our own NumPy code. Featurisation (imputation, one-hot, fixed min-max scaling) lives in
`saga_trainer/task.py`; Go sends raw rows.

## Layout

- `saga_trainer/`: `task.py` (features, CSV), `mlp.py` (training, FedAvg), `forest.py` (training, tree export,
  merge), `blobs.py` (blob validation), `metrics.py`, `cli.py`.
- `sim/generate.py`: writes the frozen synthetic hospitals to `backend/internal/node/seed/fl/`.
- `sim/simulate.py`: runs the protocol in process and checks that the federated model beats each local model.
- `tests/`: pytest suite.

## Run (Docker only; run from the repo root, Git Bash needs `MSYS_NO_PATHCONV=1`)

```sh
# image
docker build -t saga/trainer:dev trainer

# tests
docker run --rm -v "$PWD/trainer:/src" -w /src python:3.12.16-slim \
  sh -c "pip install -q -r requirements.txt -r requirements-dev.txt && python -m pytest -q -p no:cacheprovider"

# synthetic data + simulator
docker run --rm -v "$PWD:/repo" -w /repo/trainer python:3.12.16-slim \
  sh -c "pip install -q -r requirements.txt && python sim/generate.py && python sim/simulate.py"

# one job, locked down like the node runs it
docker run --rm --read-only --tmpfs /tmp --network none --user 65532:65532 \
  -v "$PWD/some-job:/jobs" saga/trainer:dev python -m saga_trainer /jobs/job.json
```
