# Pinned versions

Current stable at build time. Update this file whenever a pin changes.

| Component | Version | Pinned in |
| --- | --- | --- |
| Go | 1.27.4 | `services/*/go.mod`, `tests/e2e/go.mod`, Dockerfiles (`golang:1.27.4`) |
| Runtime image | `gcr.io/distroless/static-debian12:nonroot` | Dockerfiles |
| Java | 25 (Temurin 25 build, `gcr.io/distroless/java25-debian13:nonroot` runtime) | `services/bank-emulator/pom.xml`, Dockerfile, `services.yml` |
| Spring Boot | 4.2.1 (also sets the versions of the other Java libraries) | `services/bank-emulator/pom.xml` |
| Maven | 3.10.3 (image build and wrapper; keep them the same, see the Dockerfile) | `services/bank-emulator/Dockerfile`, `.mvn/wrapper/maven-wrapper.properties` |
| Node | 26.15.1 (build), `gcr.io/distroless/nodejs26-debian13:nonroot` (runtime) | `services/web-app/Dockerfile`, `services.yml` |
| Next.js / React | 16.5.3 / 19.3.1 | `services/web-app/package.json` |
| TypeScript / Biome / Vitest / Playwright | 7.1.2 / 2.6.11 / 5.1.2 / 1.66.1 | `services/web-app/package.json` |
| go-chi/chi | v5.5.0 | `services/ledger-api/go.mod` |
| jackc/pgx | v5.13.0 | `services/ledger-api/go.mod` |
| pressly/goose | v3.30.2 | `services/ledger-api/go.mod` |
| twmb/franz-go | v1.22.3 (v1.22.4 in `observer`, which its `kadm` needs) | `services/*/go.mod` |
| twmb/franz-go/pkg/kadm | v1.20.1 | `services/observer/go.mod` |
| prometheus/client_golang | v1.25.0 | `services/*/go.mod` |
| google/uuid | v1.6.0 | `services/*/go.mod` |
| testcontainers-go (+ postgres module) | v0.45.0 | `services/ledger-api/go.mod` |
| Postgres (compose) | 19.0 | `docker-compose.yml` |
| Postgres (integration tests) | 19.0-alpine | `services/ledger-api/internal/store/store_integration_test.go`, `BankEmulatorTest.java` |
| Kafka | apache/kafka 4.4.0 | `docker-compose.yml` |
| golangci-lint | v2.15.0 | `Makefile` |
| Terraform | 1.17.2 (`required_version = "~> 1.17"`) | `infra/**/versions.tf`, CI |
| google provider | 8.12.0 (`~> 8.12`) | `infra/**/versions.tf` + lock files |
| helm provider | 3.3.0 (`~> 3.3`) | `infra/envs/dev`, `infra/test/fixtures/platform` |
| argo-cd chart | 10.20.0 (Argo CD 3.6.3) | `infra/envs/dev/argocd.tf` |
| argocd-apps chart | 2.0.10 | `infra/envs/dev/argocd.tf` |
| Strimzi chart | 1.3.1 | `deploy/platform/strimzi-operator.yaml` |
| Kafka (cluster) | 4.3.2 | `deploy/platform/mos-kafka/kafka.yaml` |
| cloudnative-pg chart | 0.29.2 (operator 1.30.2) | `deploy/platform/cnpg-operator.yaml` |
| kube-prometheus-stack | 94.1.0 | `deploy/platform/kube-prometheus-stack.yaml` |
| terratest / testify | v1.0.1 / v1.12.1 | `infra/test/go.mod` |
| Helm (CLI) | v4.3.2 | CI `azure/setup-helm` |
| yq | v4.54.3 (preinstalled on the ubuntu-24.04 runner image) | `.github/workflows/services.yml` |
| Trivy | v0.76.2 | `.github/workflows/services.yml` |
| GitHub Actions | checkout v7.0.1, setup-go v7.1.0, setup-java v6.3.0, setup-node v7.2.0, golangci-lint-action v9.3.0, trivy-action v0.36.0, auth v3.0.0, setup-helm v5.1.0, setup-terraform v4.0.1, github-script v9.0.0, upload-artifact v7.0.2 (all SHA-pinned) | `.github/workflows/*.yml` |
