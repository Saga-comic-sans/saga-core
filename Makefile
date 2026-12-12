# saga developer workflow. Run `make help` for targets.

COMPOSE     := docker compose -f deploy/compose/docker-compose.yml
# Pinned codegen tools (run without installing them): see guides/contracts.md
OAPI_CODEGEN := github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
OPENAPI_TS   := openapi-typescript@7.13.0
SQLC_IMAGE  := sqlc/sqlc:1.31.1
BUF_IMAGE   := bufbuild/buf:1.76.0
GOOSE       := github.com/pressly/goose/v3/cmd/goose@v3.30.2
HOSPITALS   := a b c
DOCKER_USER := $(shell id -u):$(shell id -g)
BACKEND     := backend
NODES       ?= node-a node-b node-c
PKI         = PKI_OUT=$(PKI_OUT) deploy/pki/pki.sh
PKI_OUT     := deploy/pki/out
TRAINER_IMAGE := saga/trainer:dev
PYTHON_IMAGE  := python:3.12.16-slim
# trainer tests and simulator: as you, in a throwaway venv, repo mounted (nothing to install)
TRAINER_RUN   = docker run --rm -u $(DOCKER_USER) -e HOME=/tmp -e PYTHONDONTWRITEBYTECODE=1 -e PIP_DISABLE_PIP_VERSION_CHECK=1 \
                -v "$(CURDIR)":/repo -w /repo/trainer $(PYTHON_IMAGE) sh -c

.DEFAULT_GOAL := help
.PHONY: help gen gen-sqlc gen-buf gen-openapi gen-openapi-ts gen-check certs certs-node certs-renew \
        certs-list certs-clean build up down clean logs status test test-chaos \
        partition heal cut link migrate-new check-h check-pair seed \
        check check-ai check-arch fmt-check web-check hooks new-feature \
        trainer-build trainer-test trainer-sim

help: ## Show this help
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

## ---------------------------------------------------------------- codegen
gen: gen-sqlc gen-buf ## Generate sqlc + protobuf code in backend/ (via Docker, nothing to install)

gen-sqlc:
	@if ls $(BACKEND)/internal/database/queries/*.sql >/dev/null 2>&1; then \
		docker run --rm -u $(DOCKER_USER) -v "$(CURDIR)/$(BACKEND)":/src -w /src $(SQLC_IMAGE) generate && echo "sqlc: ok"; \
	else \
		echo "sqlc: no queries in $(BACKEND)/internal/database/queries yet, skipping"; \
	fi

gen-buf:
	docker run --rm -u $(DOCKER_USER) -e HOME=/tmp -v "$(CURDIR)/$(BACKEND)":/workspace -w /workspace $(BUF_IMAGE) generate
	@echo "buf: ok"

gen-openapi: ## Generate Go models from backend/api/openapi.yaml (oapi-codegen, pinned)
	cd $(BACKEND) && go run $(OAPI_CODEGEN) -config api/oapi-codegen.yaml api/openapi.yaml
	@echo "oapi-codegen: ok"

gen-openapi-ts: ## Generate web/src/shared/api/schema.gen.ts from the spec (openapi-typescript, pinned)
	mkdir -p web/src/shared/api
	cd web && pnpm dlx $(OPENAPI_TS) ../$(BACKEND)/api/openapi.yaml -o src/shared/api/schema.gen.ts
	@echo "openapi-typescript: ok"

## ---------------------------------------------------------------- quality gate
GENERATED_PATHS := $(BACKEND)/gen $(BACKEND)/internal/database/sqlc $(BACKEND)/internal/node/api/gen web/src/shared/api/schema.gen.ts

gen-check: gen gen-openapi gen-openapi-ts ## Regenerate everything and fail if the committed generated code is stale
	@git diff --quiet -- $(GENERATED_PATHS) && test -z "$$(git ls-files --others --exclude-standard -- $(GENERATED_PATHS))" \
		|| { git status --short -- $(GENERATED_PATHS); echo "generated code is stale: run make gen gen-openapi gen-openapi-ts and commit the result"; exit 1; }

check: check-ai check-arch fmt-check test web-check ## The one gate: AI environment, architecture, gofmt, Go tests, web typecheck + build

check-ai: ## Check guides, skills, agents, hooks and AGENTS.md agree
	node scripts/check-ai-environment.mjs

check-arch: ## Architecture checkers for web and backend
	node web/scripts/check-architecture.mjs
	node backend/scripts/check-architecture.mjs

fmt-check: ## Fail when gofmt would change a Go file
	@out=$$(gofmt -l $(BACKEND)); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

web-check: ## Typecheck and build the web app
	cd web && pnpm build

hooks: ## Enable the git hooks (pre-commit, commit-msg) for this clone
	git config core.hooksPath .githooks

new-feature: ## Create a web feature, e.g. NAME=patients
	@printf '%s' "$$NAME" | grep -Eqx '[a-z][a-z0-9-]*' || { echo "usage: make new-feature NAME=<kebab-name>"; exit 1; }
	node web/scripts/new-feature.mjs "$$NAME"

## ---------------------------------------------------------------- build/run
certs: ## DEV-ONLY per-node PKI: root, intermediate per node in NODES, service certs
	@test -f $(PKI_OUT)/root.crt || $(PKI) init-root
	@for n in $(NODES); do \
		test -f $(PKI_OUT)/$$n/ca.crt || $(PKI) new-node $$n || exit 1; \
		$(PKI) issue $$n || exit 1; \
	done

certs-node: ## Admit one node and issue its certs, e.g. NODE=node-d
	@test -n "$(NODE)" || { echo "usage: make certs-node NODE=node-<id>"; exit 1; }
	@test -f $(PKI_OUT)/root.crt || { echo "no root yet: run make certs first"; exit 1; }
	$(PKI) new-node $(NODE)
	$(PKI) issue $(NODE)

certs-renew: ## Reissue the service certs of every node that has an intermediate
	@for d in $(PKI_OUT)/node-*/; do \
		test -f $$d/ca.crt || continue; \
		$(PKI) renew $$(basename $$d) || exit 1; \
	done

certs-list: ## Show the expiry of the root, each intermediate and each service cert
	@$(PKI) list

certs-clean: ## Delete deploy/pki/out (all dev keys and certs)
	rm -rf $(PKI_OUT)

build: trainer-build ## Compile Go and build all Docker images (the trainer image included)
	cd $(BACKEND) && go build ./...
	$(COMPOSE) build

up: certs trainer-build ## Start the full stack (nodes a, b, c, NATS linked directly) and wait until healthy
	$(COMPOSE) up -d --build --wait

down: ## Stop the stack (keeps volumes)
	$(COMPOSE) down

clean: ## Stop the stack and DELETE all volumes (postgres, nats, pd data)
	$(COMPOSE) down -v

logs: ## Follow logs (optionally S=<service>, e.g. S=node-a)
	$(COMPOSE) logs -f --tail=100 $(S)

status: ## Show each hospital node's /healthz
	@for h in $(HOSPITALS); do \
		port=808$$(printf '%d' $$(( $$(printf '%d' "'$$h") - 96 ))); \
		printf "hospital_%s  :%s  " $$h $$port; \
		curl -s -m 3 localhost:$$port/healthz || echo unreachable; \
	done

test: ## go vet + unit tests
	cd $(BACKEND) && go vet ./... && go test ./...

test-chaos: ## Mesh tests (permissions, cut links, restarts) against the running stack (make up)
	cd $(BACKEND) && go test -tags chaos -count=1 ./test/chaos/

seed: check-h ## Reset hospital H to the demo data (SAGA_DEMO=1 only), e.g. H=a
	$(COMPOSE) exec node-$(H) /node seed

## ---------------------------------------------------------------- federated-learning trainer
trainer-build: ## Build the federated-learning trainer image (saga/trainer:dev); nodes start it per job
	docker build -t $(TRAINER_IMAGE) trainer

trainer-test: ## Trainer unit tests (pytest in a Python container)
	$(TRAINER_RUN) 'python -m venv /tmp/venv && /tmp/venv/bin/pip install -q -r requirements.txt -r requirements-dev.txt \
		&& /tmp/venv/bin/python -m pytest -q -p no:cacheprovider tests'

trainer-sim: ## Generate the synthetic FL data (backend/internal/node/seed/fl/*.csv) and simulate a federated run
	$(TRAINER_RUN) 'python -m venv /tmp/venv && /tmp/venv/bin/pip install -q -r requirements.txt \
		&& /tmp/venv/bin/python sim/generate.py && /tmp/venv/bin/python sim/simulate.py'

## ---------------------------------------------------------------- recovery
recover: ## Recover a destroyed node after revoke + re-admit: PD and backup only, restore, start the rest, e.g. NODE=node-b
	@test -n "$(NODE)" || { echo "usage: make recover NODE=node-<h>"; exit 1; }
	deploy/recovery/recover.sh $(NODE)

drill-restore: ## DEV ONLY: write data, destroy a node, revoke, re-admit, recover and verify, e.g. NODE=node-b
	deploy/recovery/drill-restore.sh $(or $(NODE),node-b)

drill-decommission: ## Decommission a node and verify revocation, ownership transfer and RF, e.g. NODE=node-x1 NEW_OWNER=node-a
	@test -n "$(NODE)" || { echo "usage: make drill-decommission NODE=<node> NEW_OWNER=<node>"; exit 1; }
	deploy/recovery/drill-decommission.sh $(NODE) $(or $(NEW_OWNER),node-a)

drill-pd-quorum: ## DEV ONLY: lose two PD voters for good and recover from the third, e.g. SURVIVOR=node-a
	deploy/recovery/drill-pd-quorum.sh $(or $(SURVIVOR),node-a)

## ---------------------------------------------------------------- chaos
check-h:
	@case "$(H)" in a|b|c) ;; *) echo "usage: make $(MAKECMDGOALS) H=a|b|c"; exit 1;; esac

check-pair:
	@case "$(A)$(B)" in ab|ba|ac|ca|bc|cb) ;; *) echo "usage: make $(MAKECMDGOALS) A=a|b|c B=a|b|c (two different nodes)"; exit 1;; esac

# pair network of two nodes: saga-wan-ab, saga-wan-ac, saga-wan-bc
pair = saga-wan-$(firstword $(sort $(1) $(2)))$(lastword $(sort $(1) $(2)))

partition: check-h ## Cut node H off every other node (all its pair networks), e.g. H=a
	@for o in $(filter-out $(H),$(HOSPITALS)); do \
		$(MAKE) -s cut A=$(H) B=$$o; \
	done

heal: check-h ## Reconnect node H to every other node, e.g. H=a
	@for o in $(filter-out $(H),$(HOSPITALS)); do \
		$(MAKE) -s link A=$(H) B=$$o; \
	done

cut: check-pair ## Cut the link between two nodes, e.g. A=a B=b
	@for h in $(A) $(B); do for s in nats node; do \
		docker network disconnect $(call pair,$(A),$(B)) saga-$$s-$$h && echo "disconnected saga-$$s-$$h from $(call pair,$(A),$(B))"; \
	done; done

link: check-pair ## Restore the link between two nodes, e.g. A=a B=b
	@for h in $(A) $(B); do \
		docker network connect --alias nats.node-$$h.saga $(call pair,$(A),$(B)) saga-nats-$$h && \
		docker network connect --alias grpc.node-$$h.saga $(call pair,$(A),$(B)) saga-node-$$h && \
		echo "reconnected saga-nats-$$h and saga-node-$$h to $(call pair,$(A),$(B))"; \
	done

## ---------------------------------------------------------------- db
migrate-new: ## Create a goose SQL migration, e.g. NAME=create_patients
	@test -n "$(NAME)" || (echo "usage: make migrate-new NAME=<name>"; exit 1)
	go run $(GOOSE) -dir $(BACKEND)/db/migrations -s create $(NAME) sql
