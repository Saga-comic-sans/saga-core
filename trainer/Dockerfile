# SAGA federated-learning trainer. One container per job:
#   docker run --rm --read-only --tmpfs /tmp --network none -v <job folder>:/jobs/<id> \
#     saga/trainer python -m saga_trainer /jobs/<id>/job.json
FROM python:3.12.16-slim

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PIP_DISABLE_PIP_VERSION_CHECK=1 \
    HOME=/tmp

COPY requirements.txt /tmp/requirements.txt
RUN pip install --no-cache-dir -r /tmp/requirements.txt && rm /tmp/requirements.txt

WORKDIR /app
COPY saga_trainer /app/saga_trainer

USER 65532:65532
