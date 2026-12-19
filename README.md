# mini-MOS

[![services](https://github.com/nipunasudha/mini-mos/actions/workflows/services.yml/badge.svg)](https://github.com/nipunasudha/mini-mos/actions/workflows/services.yml)
[![infra-plan](https://github.com/nipunasudha/mini-mos/actions/workflows/infra-plan.yml/badge.svg)](https://github.com/nipunasudha/mini-mos/actions/workflows/infra-plan.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/nipunasudha/mini-mos?filename=services%2Fledger-api%2Fgo.mod)](services/ledger-api/go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

mini-MOS is a small money platform. A client's pay arrives as a deposit, the platform splits it into pots (rent, power, phone, living), and bills are paid out of those pots, through a bank, when they fall due. If a pot cannot cover a bill, the platform raises a shortfall warning. If the bank returns a payment, the money goes back to the pot and the bill is tried again on the next deposit.

![A recording of the web app: a client deposits their pay, and the map beside the page lights up as the message moves through the outbox and Kafka to the bill scheduler](docs/img/web-app.gif)

*The web app. A client deposits their pay on the left, and the panel on the right shows each message as it moves through the system.*

What this demonstrates:

- **Money is never lost or applied twice.** An idempotency key and a unique index stop a bill being paid twice, a transactional outbox keeps the ledger and Kafka in step, and the consumer is idempotent, so replaying every event pays nothing twice.
- **Payments that finish later.** `bank-emulator`, a Spring Boot service, plays the outside bank: it accepts a payment at once and reports the result by webhook. The ledger holds the money in between, and copes with a bank that is down, slow, repeats itself or says no.
- **A system you can look into.** The web app has a client side and an admin side, and next to every page a live map shows each message moving through the ledger, Kafka, the scheduler and the bank.
- **GitOps on private GKE.** Terraform builds the cluster, Argo CD fills it through an app-of-apps and an ApplicationSet, and CI pushes images without a stored key, using Workload Identity Federation.
- **Four layers of tests.** Unit tests, integration tests against a real Postgres (in Go and Java), end-to-end tests across the whole system and in a real browser, and Terratest for the infrastructure.
- **Observability.** Prometheus scrapes every service, a Grafana dashboard follows the money, and alerts fire when Kafka consumer lag builds up, events are stuck in the outbox, or a payment gets no answer from the bank.

## Architecture

How money moves. `notifier` was added after the other two services by a single pull request ([#1](https://github.com/nipunasudha/mini-mos/pull/1)): one service folder and a 14-line values file, with no change to CI, the Makefile or the chart. It shows how little a new service needs. `bank-emulator` came later as the first service not written in Go, so it also needed a few one-time changes: CI and the Makefile learned to build Java, and the chart gained an optional writable `/tmp`. `web-app` did the same for Node.

```mermaid
flowchart LR
  client([Client or admin]) --> web["web-app"]
  web -->|"deposit (Idempotency-Key)"| ledger["ledger-api"]
  ledger -->|"ledger + outbox, one transaction"| pg[("Postgres")]
  ledger -->|"outbox relay"| dep{{"Kafka: deposits.allocated"}}
  dep --> sched["bill-scheduler"]
  sched -->|"HTTP: pay bill"| ledger
  ledger -->|"HTTP: send payment"| bank["bank-emulator"]
  bank -->|"webhook: settled or returned"| ledger
  sched -->|"not enough in pot"| short{{"Kafka: pots.shortfall"}}
  short --> notifier["notifier"]
  ledger -->|"outbox relay"| pay{{"Kafka: payments"}}
  dep & short & pay -.->|"reads only"| obs["observer"]
  obs -.->|"live stream"| web
  prom["Prometheus"] -.->|scrapes| ledger
  prom -.->|scrapes| sched
  prom -.->|scrapes| bank
  prom -.->|"scrapes lag"| exp["kafka-exporter"]
  graf["Grafana"] --> prom
```

How code reaches the cluster. CI never talks to the cluster. It pushes an image and commits the new tag to Git, and Argo CD, running inside the cluster, pulls that change.

```mermaid
flowchart LR
  dev([Developer]) -->|"pull request, merge"| gh["GitHub repo"]
  gh --> ci["GitHub Actions: test, build, scan"]
  ci -->|"push image, keyless via WIF"| ar["Artifact Registry"]
  ci -->|"commit new image tag"| gh
  subgraph gke ["Private GKE cluster"]
    argo["Argo CD"] --> apps["Platform and services"]
  end
  argo -->|"pulls from Git"| gh
  ar -->|"nodes pull images"| apps
```

## Screenshots

The web app just after a new client's first deposit. The phone bill is with the bank, with its $45.00 held until the bank answers, and the rent and power pots are still short:

![The web app: a client's pots and bills on the left, the live map and Kafka messages on the right](docs/img/web-app.png)

The Grafana dashboard under steady deposits. `bill-scheduler` was stopped for two and a half minutes, so consumer lag climbed past the alert line at 20, then drained as soon as it restarted:

![Grafana dashboard for mini-MOS](docs/img/grafana.png)

The Argo CD app tree on GKE, with the platform and every service synced and healthy:

![Argo CD application tree](docs/img/argocd.png)

## Quickstart (local, with Docker)

You need Docker, Go and `jq`.

```sh
git clone https://github.com/nipunasudha/mini-mos.git && cd mini-mos
make compose-up     # builds and starts Postgres, Kafka and every service
open http://localhost:8084   # the web app (on Linux, open it in a browser yourself)
make e2e            # end-to-end tests against that stack (the tests take about 20 seconds)
make e2e-web        # browser tests of the web app against the same stack (needs Node 22.12 or newer)
make demo           # a readable walk through a deposit, a shortfall and a payment
make compose-down   # stops everything and deletes the data
```

In the web app, sign in as the admin in one tab and create a client, then sign in as that client in another tab and make a deposit. There are no passwords, so keep it on your own machine.

`make e2e` starts the stack itself if it is not already running, so it also works as the first command after the clone. If port 5432 is already taken, for example by a Postgres installed on your machine, put `POSTGRES_PORT=5433` in front of the `make` commands. If you have a local stack from before `bank-emulator` existed, run `make compose-down` once first, because its database is only created on an empty volume.

### On GKE

The same system, web app included, runs on a private GKE cluster that Terraform builds and Argo CD fills. Nothing is open to the internet, so you reach the web app through a port-forward. [docs/runbook.md](docs/runbook.md) covers the one-time setup, the daily pause and unpause, a guided tour of the running system and what to do when something breaks.

## Repository layout

| Path | Contents |
| --- | --- |
| `services/` | Go services (`ledger-api`, `bill-scheduler`, `notifier`, `observer`), one `go.mod` each, a Spring Boot service (`bank-emulator`) with a `pom.xml`, and a Next.js app (`web-app`) with a `package.json` |
| `charts/service/` | the shared Helm chart every service deploys with |
| `deploy/` | Argo CD apps: platform (operators, Kafka, Postgres, observability) and per-service values |
| `infra/` | Terraform: network, GKE, Artifact Registry and Workload Identity Federation, plus the Terratest tests in `infra/test/` |
| `tests/e2e/` | black-box system tests in Go that run against compose or GKE |
| `scripts/` | `demo.sh` (a walk through the money flow), `demo-traffic.sh` (steady deposits for the dashboards), `redeliver.sh` (replay every event), `scheduler.sh` (stop or start bill-scheduler on the cluster) |
| `docker-compose.yml` | the local stack |
| `.github/workflows/` | CI: `services.yml` builds and promotes images, `infra-plan.yml` checks Terraform, `alerts.yml` tests the alert rules |
| `docs/` | [decisions](docs/decisions.md), [versions](docs/versions.md), [runbook](docs/runbook.md) |

## Design choices

Every choice, with what was rejected, is in [docs/decisions.md](docs/decisions.md). The ones that matter most:

- **Idempotency key and one live payment per bill.** The key makes a retried request safe, and a unique index guarantees a bill is paid once even if the application code has a bug. Only a payment the bank returned stops counting, so the bill can be tried again.
- **Money waits in a holding account.** A bill is `processing` until the bank answers, and its money sits in `external:clearing`. The bank is never called while a pot is locked, so a slow bank cannot block a client.
- **Transactional outbox.** A deposit and its Kafka event are written in one database transaction, and a relay publishes the event afterwards, so the ledger and Kafka can never disagree about whether a deposit happened.
- **Watching changes nothing.** `observer` joins no consumer group and calls only read endpoints, so stopping it never affects a payment. It has one stream address for an admin and another for a single client, because a filter that somebody can forget would one day show a client everybody's money.
- **Client and admin are kept apart on the server.** Each side has its own cookie, sent only to its own pages. Every read and every action checks it, and a client's ID comes only from there.
- **At-least-once delivery with an idempotent consumer.** `bill-scheduler` commits an offset only after it has handled a record, so a crash causes a replay and never a loss, and a replay pays nothing twice. `scripts/redeliver.sh` proves it.
- **Double-entry ledger.** Every movement is a transaction whose entries sum to zero, and a balance is a sum of entries, so the books can be checked at any time.
- **Strimzi and CloudNativePG run in the cluster.** Operators and custom resources are what a platform team works with, and they cost nothing extra. Cloud SQL is the production choice.
- **GitOps pull, with app-of-apps and an ApplicationSet.** One root app installs the platform in sync-wave order, and the ApplicationSet turns each folder in `deploy/services/` into a running app, so a new service is one folder and one pull request.
- **Keyless CI with Workload Identity Federation.** GitHub proves who it is with a short-lived token, so no service account key is stored anywhere, and only this repo can push images.
- **Private, spot, zonal GKE.** Nodes have no public IPs, the control plane is reached through its DNS endpoint with a Google login instead of an IP allow-list, and spot nodes are cheap, which is enough for a demo cluster that does not need to be highly available.
- **Terratest in tiers.** Static and plan checks are free and run in CI, while the tier that builds a real cluster runs only on a developer's machine, so CI never has apply rights.
- **Pause instead of destroy.** Deleting only the node pool brings the daily cost to almost nothing and a restart takes about ten minutes, while a full rebuild spends about twenty minutes recreating the cluster.
- **A shared chart with no shared Go library.** Services duplicate a few lines of helper code so each stays independent, and the chart gives them one common deployment contract.

## Testing

There are four layers. Unit tests (`make test`) check the logic, such as allocation and retry maths. Integration tests (`make test-integration`) run the real database transactions against a throwaway Postgres started by Docker; the ones for `bank-emulator` also need JDK 25. End-to-end tests (`make e2e`) check the guarantees across HTTP, Postgres, Kafka, the scheduler and the bank, and `make e2e-web` checks the web app in a real browser. Both suites also run against GKE through port-forwards ([runbook, section 8](docs/runbook.md#8-guided-tour)). Terratest checks the infrastructure itself in three tiers: `make infra-test-static` and `make infra-test-plan` are free, and `make infra-test-live` builds a real cluster. The Prometheus alert rules have their own unit tests (`make test-alerts`, using promtool). `make lint` runs `go vet` and golangci-lint, and Biome and the type check for the web app.

## What I'd do next

- **Signed webhooks.** Only a NetworkPolicy stops something else in the cluster from telling `ledger-api` that a payment settled. A real bank would sign each call with a shared secret.
- **A retry limit for returned payments.** A payee whose account is closed for good is tried again on every deposit, forever.
- **Real sign-in.** The web app separates clients from admins but does not ask for a password, so it only runs on localhost or through a port-forward. OpenID Connect would replace the sign-in page; the sessions and checks behind it stay the same.
- **KrakenD with JWT and rate limits.** `ledger-api` itself has no authentication. A gateway makes sense once something other than the web app, such as a mobile app, needs to call it.
- **Argo Rollouts canary with Prometheus analysis.** New versions would take a small share of traffic first and roll back by themselves if error rate or latency worsens.
- **Cloud SQL and Secret Manager.** A managed database brings backups, failover and patching, and Secret Manager keeps credentials out of cluster Secrets.
- **Per-environment roots or Terragrunt, plus policy (Kyverno or OPA).** One environment is not enough for staging and production, and policy would stop unsafe manifests before they are admitted to the cluster.
- **OpenTelemetry tracing across Kafka.** Metrics show that something is slow, and a trace that follows a deposit from the API through Kafka to the payment would show where.
