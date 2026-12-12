"""Model blobs are plain JSON. Nothing in the package may deserialise Python objects."""

import re

from conftest import TRAINER_ROOT

FORBIDDEN = re.compile(r"pickle|joblib\.load|marshal\.loads?|shelve|dill|cloudpickle", re.IGNORECASE)


def test_package_never_uses_pickle():
    offenders = []
    for path in sorted((TRAINER_ROOT / "saga_trainer").rglob("*.py")):
        for no, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
            if FORBIDDEN.search(line):
                offenders.append(f"{path.name}:{no}: {line.strip()}")
    assert not offenders, "\n".join(offenders)
