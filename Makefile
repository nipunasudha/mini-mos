# Every folder under services/ is a service, so a new one needs no edit here.
# Its build file says which language it is: go.mod, pom.xml or package.json.
GO_SERVICES := $(patsubst services/%/go.mod,%,$(wildcard services/*/go.mod))
JAVA_SERVICES := $(patsubst services/%/pom.xml,%,$(wildcard services/*/pom.xml))
NODE_SERVICES := $(patsubst services/%/package.json,%,$(wildcard services/*/package.json))
# macOS can have several JDKs, so ask it for 25; elsewhere JAVA_HOME must already point to one.
JDK := $(shell /usr/libexec/java_home -v 25 2>/dev/null || echo "$$JAVA_HOME")
# Pinned: lint results should not change because a new linter release came out.
LINT_IMAGE := golangci/golangci-lint:v2.15.0
# One line per test and a total per service (go test alone reports per package).
# go run fetches the pinned version on first use; nothing to install.
TESTSUM := go run gotest.tools/gotestsum@v1.13.0 --format testname --format-hide-empty-pkg

.PHONY: compose-up compose-down test test-integration test-alerts lint e2e e2e-web demo traffic infra-up infra-pause infra-down

compose-up:
	docker compose up -d --build --wait --quiet-build

compose-down:
	docker compose down -v

test:
	@for s in $(GO_SERVICES); do echo "== $$s"; (cd services/$$s && $(TESTSUM) -- -race ./...) || exit 1; done
	@for s in $(NODE_SERVICES); do echo "== $$s"; (cd services/$$s && npm ci --silent && npm test) || exit 1; done

# Needs Docker: testcontainers starts a throwaway Postgres. Java services have only this kind
# of test, so they run here and not in `make test`.
test-integration:
	@for s in $(GO_SERVICES); do echo "== $$s"; (cd services/$$s && $(TESTSUM) -- -race -tags integration ./...) || exit 1; done
	@for s in $(JAVA_SERVICES); do echo "== $$s"; (cd services/$$s && JAVA_HOME="$(JDK)" ./mvnw -q -B verify) || exit 1; done

# Alert rules have unit tests (promtool). promtool reads a plain rule file, not the
# PrometheusRule wrapper Argo CD deploys, so the rules are extracted next to the tests first
# (git-ignored). Every *.test.yaml in the folder runs, so a new test needs no edit here.
ALERTS := deploy/platform/mos-observability
PROMTOOL := docker run --rm -v "$(CURDIR)/$(ALERTS)/tests:/w" -w /w --entrypoint promtool prom/prometheus:v3.16.0

test-alerts:
	@yq e '.spec' $(ALERTS)/prometheusrule.yaml > $(ALERTS)/tests/rules.yaml
	@$(PROMTOOL) test rules $(notdir $(wildcard $(ALERTS)/tests/*.test.yaml))

# Each Go service is its own module, so golangci-lint must run inside each directory.
lint:
	@for s in $(GO_SERVICES); do \
		(cd services/$$s && go vet ./...) || exit 1; \
		docker run --rm -v "$(CURDIR)/services/$$s:/app" -w /app $(LINT_IMAGE) golangci-lint run || exit 1; \
	done
	@for s in $(NODE_SERVICES); do (cd services/$$s && npm ci --silent && npm run lint) || exit 1; done

# compose-up --wait only knows containers are running (distroless images have no
# healthcheck), so poll /readyz from the host before starting the tests.
# -count=1: never serve a cached result; the point is to hit the live stack.
e2e: compose-up
	@curl -sf --retry 30 --retry-delay 1 --retry-connrefused --retry-all-errors http://localhost:8080/readyz > /dev/null
	@cd tests/e2e && BASE_URL=http://localhost:8080 BANK_URL=http://localhost:8082 OBSERVER_URL=http://localhost:8083 REDELIVER_CMD="$(CURDIR)/scripts/redeliver.sh compose" $(TESTSUM) -- -tags e2e -count=1 ./...

# The web app in a real browser, against the stack that `make e2e` or `make compose-up` started.
e2e-web:
	@curl -sf --retry 30 --retry-delay 1 --retry-connrefused --retry-all-errors http://localhost:8083/readyz > /dev/null
	@curl -sf --retry 30 --retry-delay 1 --retry-connrefused --retry-all-errors http://localhost:8084/readyz > /dev/null
	@cd services/web-app && npm ci --silent && npx playwright install --only-shell chromium && npm run e2e

demo:
	scripts/demo.sh

traffic:
	scripts/demo-traffic.sh

# Terratest tiers (see Testing in the README). -timeout matters: Go's 10 minute
# default would kill an apply halfway and leave billable resources behind.
# Plan and live need GOOGLE_PROJECT and GCP credentials; live creates a cluster.
.PHONY: infra-test-static infra-test-plan infra-test-live

infra-test-static:
	cd infra/test && go test -v -count=1 -timeout 10m ./...

infra-test-plan:
	cd infra/test && go test -v -count=1 -timeout 15m -tags plan -run TestGKEStackPlan ./...

infra-test-live:
	cd infra/test && go test -v -count=1 -timeout 60m -tags provisioning -run TestGKEStackProvisioning ./...

# Daily cluster lifecycle for envs/dev. infra-down destroys the network and everything
# built on it (NAT, cluster, nodes, Argo CD) but keeps the registry, the WIF pool and the
# CI service accounts: those are free, and a deleted WIF pool ID is reserved for 30 days.
# Run the pre-destroy step in docs/runbook.md first, so no persistent disks are left behind.
# `cd infra/envs/dev && terraform destroy` (no -target) removes everything, for good.
DEV := infra/envs/dev

infra-up:
	cd $(DEV) && terraform apply

# Pause between demos: deletes the node pool only (~3 min); infra-up brings it back.
infra-pause:
	cd $(DEV) && terraform apply -var paused=true

infra-down:
	cd $(DEV) && terraform destroy -target=module.network
