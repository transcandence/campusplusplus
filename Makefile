# --- Configuration & Paths ---
COMPOSE_FILE ?= infra/compose/docker-compose.yml
SERVICES_DIR ?= services
SERVICES      = identity housing

# compose profile (legacy name: svc). domain targets use `service=`.
svc     ?= all
profile ?= $(svc)
GEN_SERVICES  = identity housing
GEN_FILES     = $(foreach s,$(GEN_SERVICES),$(SERVICES_DIR)/$(s)/api/internal/handler/generated.go)
GEN_PROTO_DIR = platform/go/gen
GEN_PUBLIC_FILES     = $(foreach s,$(GEN_SERVICES),$(SERVICES_DIR)/$(s)/api/internal/partner/generated.go)

# -- Dispatch defaults (one rule per domain, args via vars) --
service  ?=
action   ?=
step     ?= 1
mode     ?= dry
target   ?= all
check    ?= 0
lint     ?= 0
breaking ?= 0
cmd      ?=
build    ?= 0
volumes  ?= 0
images   ?= 0
tail     ?= 100
table    ?=
query    ?=
topic    ?=

# Resolve domain service: explicit `service=`, else `svc=` when it names a known service.
SERVICE := $(strip $(or $(service),$(if $(filter $(svc),$(SERVICES)),$(svc))))
SVC_API := $(SERVICES_DIR)/$(SERVICE)/api
WITH_SVC_ENV = cd $(SVC_API) && set -a && . ./.env && set +a
MAKE_CMD     := $(MAKE)


# -- Environment files --
# Local, gitignored env files and the tracked templates they come from.
ENV_FILES := infra/compose/.env api-gateway/.env \
             $(SERVICES_DIR)/identity/api/.env $(SERVICES_DIR)/housing/api/.env
ENV_DOCKER_FILES := api-gateway/.env.docker \
                    $(SERVICES_DIR)/identity/api/.env.docker \
                    $(SERVICES_DIR)/housing/api/.env.docker

# -- Secrets --
SECRETS_DIR ?= infra/compose/secrets
JWT_BITS       ?= 2048

JWT_PRIV       			:= $(SECRETS_DIR)/jwt_private_key.pem
JWT_PUB        			:= $(SECRETS_DIR)/jwt_public_key.pem
INTERNAL_TOKEN			:= $(SECRETS_DIR)/internal_token
INTERNAL_API_TOKEN	:= $(SECRETS_DIR)/internal_api_token

NGINX_CERTS_DIR ?= infra/compose/nginx/certs
NGINX_CERT      := $(NGINX_CERTS_DIR)/cert.pem
NGINX_KEY       := $(NGINX_CERTS_DIR)/key.pem

# -- Documentation --
DOCS_DIR              ?= docs
DOCS_PORT             ?= 8080
DOCS_TITLE            ?= Campus++ API Reference
DOCS_INCLUDE_INTERNAL ?= 1
DOCS_BUILDER          ?= tools/docs/build-docs.sh

CAMPUS          ?= rabat
SUPERVISOR_ID   ?= 0
SCHEDULER_TZ    ?= Africa/Casablanca
NMAX            ?= 0

# -- Demo data --
DEMO_COMPOSE_FILE ?= infra/compose/docker-compose.demo.yml
DEV_COMPOSE_FILE ?= infra/compose/docker-compose.dev.yml
DEMO_CAMPUS       ?= rabat
N                 ?= 0
DISTRIBUTION      ?= spread
SLOT_RATIO        ?= 50/50

# Identity's DSN, needed by the housing seeds to resolve partner ids (they read
# partner_companies/users from the identity database, exactly as compose wires
# it for housing-seed). Defaults to whatever the identity service .env points at.
IDENTITY_DATABASE_URL ?= $(shell sed -n 's/^DATABASE_URL=//p' \
	$(SERVICES_DIR)/identity/api/.env 2>/dev/null | head -1)

# --- Tools & Binaries ---
DOCKER_COMPOSE ?= docker compose
PNPM           ?= pnpm
GO             ?= go

export PATH := $(PATH):$(shell $(GO) env GOPATH)/bin
GO_MIGRATE     ?= $(GO) run ./cmd/migrate
# Pin golangci-lint via go run so it is built with the workspace Go toolchain
# (the system binary may be built with an older Go and reject go1.26 modules).
LINTER         ?= $(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.7.2 run
# Workspace Go modules (no module at repo root). Lint/test must run per module.
GO_MODULES    ?= api-gateway platform/go $(foreach s,$(SERVICES),$(SERVICES_DIR)/$(s)/api)
CODEGEN_CONFIG ?= $(SERVICES_DIR)/oapi-codegen.yaml
CODEGEN        ?= $(GO) run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
BUF            ?= buf

.DEFAULT_GOAL := help
.DELETE_ON_ERROR:

.PHONY: help env env-check secrets secrets-check secrets-clean \
        build up down logs ps shell restart run backup restore \
        test \
        gen \
        lint audit \
        docs \
        migrate seed seed-docker \
        db \
        scheduler e2e-housing \
        demo demo-reset demo-up demo-student demo-schedule test-7day \
        dev-up dev-down


##@ Getting started
help: ## Show commands and recipes (topic=<target|all>)
	@SERVICES="$(SERVICES)" PROFILE="$(profile)" SVC="$(svc)" ACTION="$(action)" STEP="$(step)" TARGET="$(target)" MODE="$(mode)" \
	CAMPUS="$(CAMPUS)" NMAX="$(NMAX)" DOCS_PORT="$(DOCS_PORT)" JWT_BITS="$(JWT_BITS)" SCHEDULER_TZ="$(SCHEDULER_TZ)" \
	GEN_SERVICES="$(GEN_SERVICES)" AUDIT_ARGS="$(AUDIT_ARGS)" TOPIC="$(topic)" \
		bash tools/make-help.sh $(firstword $(MAKEFILE_LIST))


##@ Environment
env: ## Create missing local .env files from the tracked .env.example templates
	@for f in $(ENV_FILES) $(ENV_DOCKER_FILES); do \
		if [ ! -f "$$f" ]; then cp "$$f.example" "$$f"; echo "created $$f from $$f.example"; fi; \
	done; \
	echo "env files present (existing files were left untouched)"

env-check: env ## Fail if a required .env value is missing or empty
	@missing=0; \
	need() { f="$$1"; shift; for k in "$$@"; do \
		v=$$(sed -n "s/^$${k}=//p" "$$f" | head -n1); \
		[ -n "$$v" ] || { echo "$$f: $$k is missing or empty"; missing=1; }; \
	done; }; \
	need infra/compose/.env POSTGRES_USER POSTGRES_PASSWORD POSTGRES_PORT; \
	need api-gateway/.env IDENTITY_URL HOUSING_URL JWT_PUBLIC_KEY_PATH; \
	need $(SERVICES_DIR)/identity/api/.env DATABASE_URL JWT_PRIVATE_KEY_PATH JWT_PUBLIC_KEY_PATH; \
	need $(SERVICES_DIR)/housing/api/.env DATABASE_URL; \
	[ $$missing -eq 0 ] || { echo "fix the values above (compare against the matching .env.example)"; exit 1; }


##@ Secrets
secrets: $(JWT_PRIV) $(JWT_PUB) $(INTERNAL_TOKEN) $(INTERNAL_API_TOKEN) $(NGINX_CERT) $(NGINX_KEY) ## Generate dev JWT keys, internal tokens and nginx cert (idempotent)

# Compose bind-mounts these files, so a missing one only surfaces much later as
# "bind source path does not exist" at container-create time. Fail early.
secrets-check: ## Verify every file-backed compose secret exists (run: make secrets)
	@missing=0; \
	for f in $(JWT_PRIV) $(JWT_PUB) $(INTERNAL_TOKEN) $(INTERNAL_API_TOKEN) $(NGINX_CERT) $(NGINX_KEY); do \
		[ -s "$$f" ] || { echo "missing secret file: $$f"; missing=1; }; \
	done; \
	[ $$missing -eq 0 ] || { echo "run: make secrets"; exit 1; }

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

$(INTERNAL_API_TOKEN):
	@mkdir -p $(SECRETS_DIR)
	@echo "Generating internal API token -> $@"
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

secrets-clean: ## Delete dev keys and the internal tokens (invalidates issued tokens)
	rm -f $(JWT_PRIV) $(JWT_PUB) $(INTERNAL_TOKEN) $(INTERNAL_API_TOKEN) $(NGINX_CERT) $(NGINX_KEY)


##@ Lifecycle
build: env-check secrets secrets-check ## Build images (profile=all|identity|housing|infra|seed)
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(profile) build

up: env-check secrets secrets-check ## Start stack (profile=all|identity|housing|infra|seed build=0|1)
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(profile) up -d $(if $(filter 1,$(build)),--build,)

down: ## Stop/remove containers (profile=... volumes=0|1 images=0|1)
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(profile) down --remove-orphans $(if $(filter 1,$(volumes)),-v,) $(if $(filter 1,$(images)),--rmi local,)

logs: ## Follow logs (profile=<profile> s=<service> tail=100)
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(profile) logs -f --tail=$(tail) $(s)

ps: ## Show container status (profile=all|identity|housing|infra|seed)
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(profile) ps

shell: ## Open shell in running container (s=<compose-service> [profile=...] [cmd=sh])
	@test -n "$(s)" || { echo "s is required (compose service name, e.g. s=postgres|identity|housing)"; exit 1; }
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(profile) exec $(s) $(or $(cmd),sh)

restart: ## Restart containers (profile=... [s=<compose-service>])
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(profile) restart $(s)

run: ## Run one-off command (s=<compose-service> cmd="..." [profile=...])
	@test -n "$(s)" || { echo "s is required (compose service name)"; exit 1; }
	@test -n "$(strip $(cmd))" || { echo "cmd is required (e.g. cmd=\"echo hi\")"; exit 1; }
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(profile) run --rm $(s) $(cmd)

backup: ## Run a one-off database backup into the backup_data volume
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile backup run --rm --build backup /usr/local/bin/backup.sh

restore: ## Restore a database from a dump in backup_data (FILE=... DB=campus_identity|campus_housing)
	@test -n "$(FILE)" || { echo "FILE is required (e.g. FILE=campus_identity_20261212T144722Z.dump)"; exit 1; }
	@test -n "$(DB)" || { echo "DB is required (campus_identity or campus_housing)"; exit 1; }
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile backup run --rm backup /usr/local/bin/restore.sh "$(FILE)" "$(DB)"


##@ Testing
test: ## Run tests (target=all|go|ts|gateway|platform|identity|housing)
	@set -eu; \
	case "$(target)" in \
	  all) \
	    $(MAKE_CMD) --no-print-directory test target=go; \
	    $(MAKE_CMD) --no-print-directory test target=ts ;; \
	  go) \
	    for t in gateway platform $(SERVICES); do $(MAKE_CMD) --no-print-directory test target=$$t; done ;; \
	  ts) \
	    echo "==> test typescript"; \
	    $(PNPM) --recursive test ;; \
	  gateway) \
	    echo "==> test gateway"; cd api-gateway && $(GO) test ./... ;; \
	  platform) \
	    echo "==> test platform"; cd platform/go && $(GO) test ./... ;; \
	  identity|housing) \
	    echo "==> test $(target)"; cd $(SERVICES_DIR)/$(target)/api && $(GO) test ./... ;; \
	  *) \
	    echo "unknown target='$(target)'. allowed: all go ts gateway platform $(SERVICES)"; exit 1 ;; \
	esac

e2e-housing: ## Run the real HTTP cleaning flow against the running stack
	@bash tools/e2e/cleaning.sh

demo: ## Seed N live cleaning requests for today and write the plan (N=0 -> all units)
	@N=$(N) CAMPUS=$(DEMO_CAMPUS) DISTRIBUTION=$(DISTRIBUTION) SLOT_RATIO=$(SLOT_RATIO) bash tools/demo/demo.sh seed

demo-reset: ## Remove the demo requests/stays and today's demo plan
	@N=$(N) CAMPUS=$(DEMO_CAMPUS) DISTRIBUTION=$(DISTRIBUTION) SLOT_RATIO=$(SLOT_RATIO) bash tools/demo/demo.sh reset

demo-student: ## Prepare student1@campus.ma for the clickable student flow
	@N=$(N) CAMPUS=$(DEMO_CAMPUS) DISTRIBUTION=$(DISTRIBUTION) SLOT_RATIO=$(SLOT_RATIO) bash tools/demo/demo.sh student

demo-schedule: ## Rebuild today's plan from the current pending requests
	@N=$(N) CAMPUS=$(DEMO_CAMPUS) DISTRIBUTION=$(DISTRIBUTION) SLOT_RATIO=$(SLOT_RATIO) bash tools/demo/demo.sh schedule

demo-up: ## Restart housing with demo calendar rules (book today, allow Sunday)
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) -f $(DEMO_COMPOSE_FILE) --profile all up -d --no-deps housing

dev-up: env-check secrets secrets-check ## Start stack with local Mailpit instead of Mailtrap (build=0|1)
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) -f $(DEV_COMPOSE_FILE) --profile all --profile dev up -d $(if $(filter 1,$(build)),--build,)

dev-down: ## Stop/remove containers started by dev-up, including Mailpit (volumes=0|1 images=0|1)
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) -f $(DEV_COMPOSE_FILE) --profile all --profile dev down --remove-orphans $(if $(filter 1,$(volumes)),-v,) $(if $(filter 1,$(images)),--rmi local,)

test-7day: ## Prove the rolling 7-day rule with the repository integration test
	cd $(SERVICES_DIR)/housing/api && TEST_DATABASE_URL="$$(sed -n 's/^DATABASE_URL=//p' .env)" $(GO) test ./internal/repository -run TestCompleteTaskClosesCleaningAndStampsUnit -v


##@ Code generation
gen: ## Regenerate/check code (target=go|ts|proto|all service=<svc> check=0|1 lint=0|1 breaking=0|1)
	@set -eu; \
	check="$(check)"; lint="$(lint)"; breaking="$(breaking)"; \
	case "$(target)" in \
	  all) \
	    if [ -n "$(SERVICE)" ]; then echo "note: target=all ignores service=$(SERVICE); generating everything"; fi; \
	    $(MAKE_CMD) --no-print-directory gen target=go check=$$check; \
	    $(MAKE_CMD) --no-print-directory gen target=ts check=$$check; \
	    $(MAKE_CMD) --no-print-directory gen target=proto check=$$check lint=$$lint breaking=$$breaking ;; \
	  go) \
	    if [ -n "$(SERVICE)" ]; then \
	      echo "$(GEN_SERVICES)" | tr ' ' '\n' | grep -qx '$(SERVICE)' || { echo "unknown service='$(SERVICE)'. allowed: $(GEN_SERVICES)"; exit 1; }; \
	      echo "==> gen go $(SERVICE)"; \
	      mkdir -p $(SERVICES_DIR)/$(SERVICE)/api/internal/handler $(SERVICES_DIR)/$(SERVICE)/api/internal/partner; \
	      $(CODEGEN) -config $(CODEGEN_CONFIG) -o $(SERVICES_DIR)/$(SERVICE)/api/internal/handler/generated.go $(SERVICES_DIR)/$(SERVICE)/contracts/openapi.yaml; \
	      tmp=$$(mktemp); printf 'package: partner\ngenerate:\n  - types\n  - gin-server\n\ncompatibility:\n  enable-auth-scopes-on-context: true\n' > "$$tmp"; \
	      $(CODEGEN) -config "$$tmp" -o $(SERVICES_DIR)/$(SERVICE)/api/internal/partner/generated.go $(SERVICES_DIR)/$(SERVICE)/contracts/openapi.public.yaml; \
	      rm -f "$$tmp"; \
	    else \
	      for s in $(GEN_SERVICES); do $(MAKE_CMD) --no-print-directory gen target=go service=$$s; done; \
	    fi; \
	    if [ "$$check" = "1" ]; then \
	      echo "==> check go generated"; \
	      if [ -n "$(SERVICE)" ]; then \
	        git diff --exit-code -- $(SERVICES_DIR)/$(SERVICE)/api/internal/handler/generated.go $(SERVICES_DIR)/$(SERVICE)/api/internal/partner/generated.go || { echo "generated code is stale, run: make gen target=go service=$(SERVICE)"; exit 1; }; \
	      else \
	        git diff --exit-code -- $(GEN_FILES) $(GEN_PUBLIC_FILES) || { echo "generated code is stale, run: make gen target=go"; exit 1; }; \
	      fi; \
	    fi ;; \
	  ts) \
	    if [ -n "$(SERVICE)" ]; then \
	      echo "$(GEN_SERVICES)" | tr ' ' '\n' | grep -qx '$(SERVICE)' || { echo "unknown service='$(SERVICE)'. allowed: $(GEN_SERVICES)"; exit 1; }; \
	      echo "==> gen ts $(SERVICE)"; \
	      $(PNPM) exec openapi-typescript $(SERVICES_DIR)/$(SERVICE)/contracts/openapi.yaml -o platform/ts/api-client/src/generated/$(SERVICE).ts; \
	    else \
	      for s in $(GEN_SERVICES); do $(MAKE_CMD) --no-print-directory gen target=ts service=$$s; done; \
	    fi; \
	    if [ "$$check" = "1" ]; then \
	      echo "==> check ts generated"; \
	      if [ -n "$(SERVICE)" ]; then \
	        git diff --exit-code -- platform/ts/api-client/src/generated/$(SERVICE).ts || { echo "generated code is stale, run: make gen target=ts service=$(SERVICE)"; exit 1; }; \
	      else \
	        git diff --exit-code -- platform/ts/api-client/src/generated || { echo "generated code is stale, run: make gen target=ts"; exit 1; }; \
	      fi; \
	    fi ;; \
	  proto) \
	    if [ -n "$(SERVICE)" ]; then echo "note: proto generation is global (ignoring service=$(SERVICE))"; fi; \
	    echo "==> gen proto"; \
	    $(BUF) generate; \
	    if [ "$$lint" = "1" ]; then echo "==> proto lint"; $(BUF) lint; fi; \
	    if [ "$$breaking" = "1" ]; then echo "==> proto breaking"; $(BUF) breaking --against '.git#branch=dev'; fi; \
	    if [ "$$check" = "1" ]; then \
	      echo "==> check proto generated"; \
	      if [ -n "$$(git status --porcelain -- $(GEN_PROTO_DIR))" ]; then echo "generated gRPC code is stale, run: make gen target=proto"; exit 1; fi; \
	    fi ;; \
	  *) echo "unknown target='$(target)'. allowed: all go ts proto"; exit 1 ;; \
	esac


##@ Quality
lint: ## Run golangci-lint and TypeScript lint
	@fail=0; \
	for m in $(GO_MODULES); do \
		echo "==> lint $$m"; \
		(cd $$m && $(LINTER)) || fail=1; \
	done; \
	echo "==> lint typescript"; \
	$(PNPM) --recursive run lint || fail=1; \
	exit $$fail

audit: ## Audit every Go module for vulnerabilities, dead code and deprecated APIs
	./tools/go-audit.sh $(AUDIT_ARGS)

##@ Documentation
# Forward -p only when DOCS_PORT was set explicitly (command line or env);
# the default port is left to the script, which moves up when it is busy.
DOCS_PORT_ARG := $(if $(filter file,$(origin DOCS_PORT)),,-p "$(DOCS_PORT)")

docs: ## Build/serve API docs (mode=serve|build)
	@set -eu; \
	m="$(mode)"; [ "$$m" = "dry" ] && m="serve"; \
	case "$$m" in \
	  build) bash $(DOCS_BUILDER) -o "$(DOCS_DIR)" -t "$(DOCS_TITLE)" -i "$(DOCS_INCLUDE_INTERNAL)" ;; \
	  serve) bash $(DOCS_BUILDER) -o "$(DOCS_DIR)" -t "$(DOCS_TITLE)" -i "$(DOCS_INCLUDE_INTERNAL)"; \
	         bash $(DOCS_BUILDER) --serve -o "$(DOCS_DIR)" $(DOCS_PORT_ARG) ;; \
	  *) echo "unknown mode='$(mode)'. allowed: serve build (default: serve)"; exit 1 ;; \
	esac


##@ Database migrations
migrate: secrets ## Run DB migration (service=<svc> action=up|down|version step=1)
	@set -eu; \
	action="$(or $(action),up)"; \
	echo "$(SERVICES)" | tr ' ' '\n' | grep -qx '$(SERVICE)' || { echo "unknown service='$(SERVICE)'. allowed: $(SERVICES)"; exit 1; }; \
	case "$$action" in \
	  up)      cmd="up" ;; \
	  down)    cmd="down $(step)" ;; \
	  version) cmd="version" ;; \
	  *) echo "unknown action='$$action'. allowed: up down version"; exit 1 ;; \
	esac; \
	echo "==> migrate $(SERVICE) $$cmd"; \
	cd $(SERVICES_DIR)/$(SERVICE)/api && set -a && . ./.env && set +a && \
		INTERNAL_TOKEN_PATH=$(abspath $(INTERNAL_TOKEN)) \
		INTERNAL_API_TOKEN_PATH=$(abspath $(INTERNAL_API_TOKEN)) \
		$(GO_MIGRATE) $$cmd


##@ Database
db: ## Postgres shell/queries (service=identity|housing action=shell|dbs|tables|describe|query table=... query="...")
	@set -eu; \
	action="$(or $(action),shell)"; \
	svc="$(SERVICE)"; \
	db=""; \
	case "$$svc" in \
	  identity) db="campus_identity" ;; \
	  housing)  db="campus_housing" ;; \
	  "") db="" ;; \
	  *) echo "unknown service='$$svc'. allowed: identity housing"; exit 1 ;; \
	esac; \
	case "$$action" in \
	  shell) \
	    test -n "$$db" || { echo "service is required (identity|housing)"; exit 1; }; \
	    $(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(profile) exec postgres sh -lc 'psql -U "$$POSTGRES_USER" -d "$$1"' sh "$$db" ;; \
	  dbs) \
	    $(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(profile) exec postgres sh -lc 'psql -U "$$POSTGRES_USER" -l' ;; \
	  tables) \
	    test -n "$$db" || { echo "service is required (identity|housing)"; exit 1; }; \
	    $(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(profile) exec postgres sh -lc 'psql -U "$$POSTGRES_USER" -d "$$1" -c "\dt"' sh "$$db" ;; \
	  describe) \
	    test -n "$$db" || { echo "service is required (identity|housing)"; exit 1; }; \
	    test -n "$(table)" || { echo "table is required (e.g. table=users)"; exit 1; }; \
	    $(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(profile) exec postgres sh -lc 'psql -U "$$POSTGRES_USER" -d "$$1" -c "\d $$2"' sh "$$db" "$(table)" ;; \
	  query) \
	    test -n "$$db" || { echo "service is required (identity|housing)"; exit 1; }; \
	    test -n "$(strip $(query))" || { echo "query is required (e.g. query=\"SELECT 1\")"; exit 1; }; \
	    $(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(profile) exec postgres sh -lc 'psql -U "$$POSTGRES_USER" -d "$$1" -c "$$2"' sh "$$db" "$(strip $(query))" ;; \
	  *) echo "unknown action='$$action'. allowed: shell dbs tables describe query"; exit 1 ;; \
	esac


##@ Seeding
seed: secrets ## Seed local DB (service=identity|housing|assignments)
	@set -eu; \
	case "$(SERVICE)" in \
	  identity|housing) \
	    echo "==> seed $(SERVICE)"; \
	    cd $(SERVICES_DIR)/$(SERVICE)/api && set -a && . ./.env && set +a && \
	      INTERNAL_TOKEN_PATH=$(abspath $(INTERNAL_TOKEN)) \
	      INTERNAL_API_TOKEN_PATH=$(abspath $(INTERNAL_API_TOKEN)) \
	      IDENTITY_DATABASE_URL="$(IDENTITY_DATABASE_URL)" \
	      $(GO) run ./cmd/seed ;; \
	  assignments) \
	    echo "==> seed housing assignments"; \
	    cd $(SERVICES_DIR)/housing/api && set -a && . ./.env && set +a && \
	      IDENTITY_DATABASE_URL="$(IDENTITY_DATABASE_URL)" \
	      $(GO) run ./cmd/seed-assignments ;; \
	  *) echo "unknown service='$(SERVICE)'. allowed: identity housing assignments"; exit 1 ;; \
	esac

seed-docker: ## Seed via one-shot container (service=identity|housing)
	@set -eu; \
	case "$(SERVICE)" in \
	  identity|housing) ;; \
	  *) echo "unknown service='$(SERVICE)'. allowed: identity housing"; exit 1 ;; \
	esac; \
	echo "==> seed-docker $(SERVICE)"; \
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(SERVICE) build $(SERVICE); \
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) --profile $(SERVICE) --profile seed run --rm $(SERVICE)-seed


##@ Scheduler
scheduler: secrets ## Run housing scheduler (mode=dry|write|daemon CAMPUS=... NMAX=... SUPERVISOR_ID=...)
	@set -eu; \
	flags="--campus $(CAMPUS) --nmax $(NMAX) --tz $(SCHEDULER_TZ)"; \
	case "$(mode)" in \
	  dry) ;; \
	  write) \
	    test "$(SUPERVISOR_ID)" != "0" || { echo "SUPERVISOR_ID is required"; exit 1; }; \
	    flags="$$flags --write --supervisor $(SUPERVISOR_ID)" ;; \
	  daemon) \
	    test "$(SUPERVISOR_ID)" != "0" || { echo "SUPERVISOR_ID is required"; exit 1; }; \
	    flags="$$flags --daemon --write --supervisor $(SUPERVISOR_ID)" ;; \
	  *) echo "unknown mode='$(mode)'. allowed: dry write daemon"; exit 1 ;; \
	esac; \
	echo "==> scheduler $(mode) (campus=$(CAMPUS))"; \
	cd $(SERVICES_DIR)/housing/api && set -a && . ./.env && set +a && \
		INTERNAL_TOKEN_PATH=$(abspath $(INTERNAL_TOKEN)) \
		$(GO) run ./cmd/scheduler $$flags

