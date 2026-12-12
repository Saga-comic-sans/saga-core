"""Errors that map to the trainer's exit codes (see docs/federated-learning.md, section 8.1)."""

EXIT_UNEXPECTED = 1
EXIT_INVALID_INPUT = 2
EXIT_TRAINING_FAILED = 3


class TrainerError(Exception):
    """Base class for errors the trainer reports in result.json."""

    exit_code = EXIT_UNEXPECTED


class InvalidInput(TrainerError):
    """The job, a CSV, a hyperparameter or a model blob is invalid. Exit code 2."""

    exit_code = EXIT_INVALID_INPUT


class TrainingFailed(TrainerError):
    """Training or aggregation could not produce a valid model. Exit code 3."""

    exit_code = EXIT_TRAINING_FAILED
