# --- Configuration & Paths ---
COMPOSE_FILE ?= infra/compose/docker-compose.yml
SERVICES_DIR ?= services
SERVICES      = identity housing
svc ?= all
GEN_SERVICES  = identity housing
GEN_FILES     = $(foreach s,$(GEN_SERVICES),$(SERVICES_DIR)/$(s)/api/internal/handler/generated.go)
GEN_PROTO_DIR = platform/go/gen
GEN_PUBLIC_FILES     = $(foreach s,$(GEN_SERVICES),$(SERVICES_DIR)/$(s)/api/internal/partner/generated.go)

##@ Secrets
SECRETS_DIR ?= infra/compose/secrets
JWT_PRIV       := $(SECRETS_DIR)/jwt_private_key.pem
JWT_PUB        := $(SECRETS_DIR)/jwt_public_key.pem
INTERNAL_TOKEN := $(SECRETS_DIR)/internal_token
JWT_BITS       ?= 2048

NGINX_CERTS_DIR ?= infra/compose/nginx/certs
NGINX_CERT      := $(NGINX_CERTS_DIR)/cert.pem
NGINX_KEY       := $(NGINX_CERTS_DIR)/key.pem

##@ Documentation
DOCS_DIR              ?= docs
DOCS_PORT             ?= 8080
DOCS_TITLE            ?= Campus++ API Reference
DOCS_INCLUDE_INTERNAL ?= 1
DOCS_BUILDER          ?= tools/docs/build-docs.sh

CAMPUS          ?= rabat
SUPERVISOR_ID   ?= 0
SCHEDULER_TZ    ?= Africa/Casablanca
NMAX            ?= 0

# --- Tools & Binaries ---
DOCKER_COMPOSE ?= docker compose
PNPM           ?= pnpm
GO             ?= go
# `go install` writes to $(go env GOPATH)/bin, which is not always on PATH.
# Exposing it here keeps `make proto-gen` working after the documented installs.
export PATH := $(PATH):$(shell $(GO) env GOPATH)/bin
GO_MIGRATE     ?= $(GO) run ./cmd/migrate
LINTER         ?= golangci-lint run
CODEGEN        ?= $(GO) run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.4.1
BUF            ?= buf

# NOTE: stable instead of latest
.DEFAULT_GOAL := help
.DELETE_ON_ERROR:

.PHONY: help secrets secrets-clean \
        build up up-identity down \
        test test-gateway test-platform \
        logs \
        seed-identity-docker seed-housing seed-housing-docker seed-assignments \
        scheduler-dry-run scheduler-write scheduler-daemon e2e-housing \
        gen gen-go gen-go-public check-gen \
        proto-gen proto-lint proto-breaking check-proto \
        lint \
        migrate \
        docs-build docs \
        $(addprefix migrate-up-,$(SERVICES)) \
        $(addprefix migrate-down-,$(SERVICES)) \
        $(addprefix migrate-version-,$(SERVICES)) \
        $(addprefix test-service-,$(SERVICES))

##@ Getting started
help:
	@printf '\nUsage: make <target> [VAR=value ...]\n'
	@printf 'Run a bare `make` to print this list.\n\n'
	@awk 'BEGIN {FS = ":.*##"} \
		/^[a-zA-Z_0-9-]+:.*?##/ { printf "  %-30s %s\n", $$1, $$2 } \
		/^##@/ { printf "\n%s\n", substr($$0, 5) }' $(MAKEFILE_LIST)
	@printf '\nCommon variables (override on the command line)\n'
	@printf '  %-30s %s\n' 'svc=<profile>'    'compose profile: all | identity | housing (default: $(svc))'
	@printf '  %-30s %s\n' 'SERVICES=...'     'services for test/migrate (default: $(SERVICES))'
	@printf '  %-30s %s\n' 'GEN_SERVICES=...' 'services with OpenAPI codegen (default: $(GEN_SERVICES))'
	@printf '  %-30s %s\n' 'COMPOSE_FILE=...' 'compose file (default: $(COMPOSE_FILE))'
	@printf '  %-30s %s\n' 'JWT_BITS=...'     'RSA key size for dev keys (default: $(JWT_BITS))'
	@printf '  %-30s %s\n' 'DOCS_PORT=...'    'starting port for `make docs` (default: $(DOCS_PORT); auto-increments if busy)'
	@printf '  %-30s %s\n' 'DOCS_INCLUDE_INTERNAL=0' 'exclude internal OpenAPI specs from `make docs-build`'
	@printf '\nExamples:\n'
	@printf '  make build svc=identity\n'
	@printf '  make up svc=identity\n'
	@printf '  make logs s=identity\n'
	@printf '  make test-service-identity\n'
	@printf '  make migrate-up-housing\n\n'

secrets: $(JWT_PRIV) $(JWT_PUB) $(INTERNAL_TOKEN) $(NGINX_CERT) $(NGINX_KEY)

$(JWT_PRIV):
	@mkdir -p $(SECRETS_DIR)
	@echo "Generating RSA-$(JWT_BITS) private key -> $@"
	@openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:$(JWT_BITS) -out $@
	@chmod 644 $@

$(JWT_PUB): $(JWT_PRIV)
	@echo "Deriving public key -> $@"
	@openssl pkey -in $(JWT_PRIV) -pubout -out $@
	@chmod 644 $@

$(INTERNAL_TOKEN):
	@mkdir -p $(SECRETS_DIR)
	@echo "Generating internal service token -> $@"
	@openssl rand -hex 32 | tr -d '\n' > $@
	@chmod 600 $@

$(NGINX_KEY):
	@mkdir -p $(NGINX_CERTS_DIR)
	@echo "Generating self-signed nginx cert -> $(NGINX_CERTS_DIR)"
	@openssl req -x509 -newkey rsa:2048 -sha256 -days 365 -nodes \
		-keyout $(NGINX_KEY) \
		-out $(NGINX_CERT) \
		-subj "/CN=localhost"
	@chmod 644 $(NGINX_CERT)
	@chmod 600 $(NGINX_KEY)

$(NGINX_CERT): $(NGINX_KEY)

secrets-clean: ## Delete dev keys and the internal token (invalidates issued tokens)
	rm -f $(JWT_PRIV) $(JWT_PUB) $(INTERNAL_TOKEN) $(NGINX_CERT) $(NGINX_KEY)

##@ Lifecycle
build: secrets ## Ensure secrets exist, then build images
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(svc) build
up:
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(svc) up -d

up-identity: ## Start PostgreSQL, migrations, and identity
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile identity up --build -d

down:
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(svc) down --remove-orphans

logs: ## Follow logs (svc=<profile>, optional s=<service>, e.g. make logs s=identity)
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(svc) logs -f --tail=100 $(s)
seed-identity-docker: ## Run the development identity seed inside Docker
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile identity build identity
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile identity --profile seed run --rm identity-seed

##@ Testing
test: test-gateway test-platform $(addprefix test-service-,$(SERVICES))
	@echo "Running TypeScript tests..."
	$(PNPM) --recursive test

test-gateway:
	cd api-gateway && $(GO) test ./...

test-platform:
	cd platform/go && $(GO) test ./...

$(addprefix test-service-,$(SERVICES)): test-service-%:
	cd $(SERVICES_DIR)/$*/api && $(GO) test ./...

e2e-housing: ## Run the real HTTP cleaning flow against the running stack
	@bash tools/e2e/cleaning.sh

##@ Code generation
gen: gen-go gen-go-public gen-ts

gen-go: $(GEN_FILES)

gen-go-public: $(GEN_PUBLIC_FILES)

gen-ts:
	npx pnpm gen

$(SERVICES_DIR)/%/api/internal/handler/generated.go: $(SERVICES_DIR)/%/contracts/openapi.yaml
	@echo "  -> $*"
	@mkdir -p $(@D)
	@$(CODEGEN) -generate types,gin-server -package handler -o $@ $<

$(SERVICES_DIR)/%/api/internal/partner/generated.go: $(SERVICES_DIR)/%/contracts/openapi.public.yaml
	@echo "  -> $*"
	@mkdir -p $(@D)
	@$(CODEGEN) -generate types,gin-server -package partner -o $@ $<

check-gen: gen
	@git diff --exit-code -- $(GEN_FILES) $(GEN_PUBLIC_FILES) || (echo "generated code is stale, run make gen"; exit 1)

proto-gen: ## Generate gRPC stubs from contracts/proto into platform/go/gen
	$(BUF) generate

proto-lint: ## Lint proto style (buf STANDARD)
	$(BUF) lint

proto-breaking: ## Fail on breaking proto changes against dev
	$(BUF) breaking --against '.git#branch=dev'

check-proto: proto-gen proto-lint ## CI guard: generated gRPC code must be committed
	@if [ -n "$$(git status --porcelain -- $(GEN_PROTO_DIR))" ]; then \
		echo "generated gRPC code is stale, run make proto-gen and commit it"; exit 1; fi

##@ Quality
lint:
	$(LINTER)
	$(PNPM) --recursive run lint

##@ Documentation
# Forward -p only when DOCS_PORT was set explicitly (command line or env);
# the default port is left to the script, which moves up when it is busy.
DOCS_PORT_ARG := $(if $(filter file,$(origin DOCS_PORT)),,-p "$(DOCS_PORT)")

docs-build: ## Build the API docs site (one page per OpenAPI spec)
	@bash $(DOCS_BUILDER) -o "$(DOCS_DIR)" -t "$(DOCS_TITLE)" -i "$(DOCS_INCLUDE_INTERNAL)"

docs: docs-build ## Build the API docs, then serve them on the first free port
	@bash $(DOCS_BUILDER) --serve -o "$(DOCS_DIR)" $(DOCS_PORT_ARG)

##@ Database migrations
$(addprefix migrate-up-,$(SERVICES)): migrate-up-%:
	cd $(SERVICES_DIR)/$*/api && set -a && . ./.env && set +a && $(GO_MIGRATE) up

$(addprefix migrate-down-,$(SERVICES)): migrate-down-%:
	cd $(SERVICES_DIR)/$*/api && set -a && . ./.env && set +a && $(GO_MIGRATE) down 1

$(addprefix migrate-version-,$(SERVICES)): migrate-version-%:
	cd $(SERVICES_DIR)/$*/api && set -a && . ./.env && set +a && $(GO_MIGRATE) version

##@ Seeding
seed-identity: ## Seed identity database with dev users (sara.benali@campus.ma, worker@campus.ma, admin@campus.ma)
	cd $(SERVICES_DIR)/identity/api && set -a && . ./.env && set +a && $(GO) run ./cmd/seed

seed-housing: ## Seed housing inventory (R1-R4 apartments, R5-R20 rooms)
	cd $(SERVICES_DIR)/housing/api && set -a && . ./.env && set +a && $(GO) run ./cmd/seed

seed-housing-docker: ## Run the housing inventory seed inside Docker
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile housing --profile seed build housing
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile housing --profile seed run --rm housing-seed

seed-assignments: ## Link seeded operators to residences (needs DATABASE_URL + IDENTITY_DATABASE_URL)
	cd $(SERVICES_DIR)/housing/api && set -a && . ./.env && set +a && $(GO) run ./cmd/seed-assignments

##@ Scheduler
scheduler-dry-run: ## Print tomorrow's cleaning plan (CAMPUS=rabat NMAX=0)
	cd $(SERVICES_DIR)/housing/api && set -a && . ./.env && set +a && \
		$(GO) run ./cmd/scheduler --campus $(CAMPUS) --nmax $(NMAX) --tz $(SCHEDULER_TZ)

scheduler-write: ## Write tomorrow's plan (requires SUPERVISOR_ID=<identity user id>)
	@test "$(SUPERVISOR_ID)" != "0" || (echo "SUPERVISOR_ID is required"; exit 1)
	cd $(SERVICES_DIR)/housing/api && set -a && . ./.env && set +a && \
		$(GO) run ./cmd/scheduler --campus $(CAMPUS) --nmax $(NMAX) --tz $(SCHEDULER_TZ) \
			--write --supervisor $(SUPERVISOR_ID)

scheduler-daemon: ## Run the daily 07:00 scheduler daemon (requires SUPERVISOR_ID)
	@test "$(SUPERVISOR_ID)" != "0" || (echo "SUPERVISOR_ID is required"; exit 1)
	cd $(SERVICES_DIR)/housing/api && set -a && . ./.env && set +a && \
		$(GO) run ./cmd/scheduler --campus $(CAMPUS) --nmax $(NMAX) --tz $(SCHEDULER_TZ) \
			--daemon --write --supervisor $(SUPERVISOR_ID)
