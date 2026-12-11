# saga developer workflow. Run `make help` for targets.

COMPOSE     := docker compose -f deploy/compose/docker-compose.yml
SQLC_IMAGE  := sqlc/sqlc:1.31.1
BUF_IMAGE   := bufbuild/buf:1.76.0
GOOSE       := github.com/pressly/goose/v3/cmd/goose@v3.30.2
HOSPITALS   := a b c
DOCKER_USER := $(shell id -u):$(shell id -g)
BACKEND     := backend

.DEFAULT_GOAL := help
.PHONY: help gen gen-sqlc gen-buf certs build up down clean logs status test \
        partition heal hub-stop hub-start migrate-new check-h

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

## ---------------------------------------------------------------- build/run
certs: ## Generate DEV-ONLY mTLS certs into deploy/pki/out (idempotent)
	deploy/pki/gen-dev-certs.sh

build: ## Compile Go and build all Docker images
	cd $(BACKEND) && go build ./...
	$(COMPOSE) build

up: certs ## Start the full stack (hub + hospitals a, b, c) and wait until healthy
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

## ---------------------------------------------------------------- chaos
check-h:
	@case "$(H)" in a|b|c) ;; *) echo "usage: make $(MAKECMDGOALS) H=a|b|c"; exit 1;; esac

partition: check-h ## Cut hospital H off the WAN (nats leaf, node, pd), e.g. H=a
	@for s in nats node pd; do \
		docker network disconnect saga-wan saga-$$s-$(H) && echo "disconnected saga-$$s-$(H)"; \
	done

heal: check-h ## Reconnect hospital H to the WAN, e.g. H=a
	@for s in nats node pd; do \
		docker network connect --alias $$s-$(H) saga-wan saga-$$s-$(H) && echo "reconnected saga-$$s-$(H)"; \
	done

hub-stop: ## Stop the shared NATS hub
	$(COMPOSE) stop nats-hub

hub-start: ## Start the shared NATS hub
	$(COMPOSE) start nats-hub

## ---------------------------------------------------------------- db
migrate-new: ## Create a goose SQL migration, e.g. NAME=create_patients
	@test -n "$(NAME)" || (echo "usage: make migrate-new NAME=<name>"; exit 1)
	go run $(GOOSE) -dir $(BACKEND)/db/migrations -s create $(NAME) sql
