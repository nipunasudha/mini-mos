# Runbook

How to set up the project, bring the cluster up and down, run the infrastructure tests, take a guided tour of the running system, and fix the things that most often go wrong.

Needs: `gcloud` (logged in), `gke-gcloud-auth-plugin` (`gcloud components install gke-gcloud-auth-plugin`), `terraform` 1.17+, `kubectl`, `gh`, `jq`, Go 1.27.

## 1. One-time bootstrap

Done once per GCP project, by hand. Only the state bucket is manual: Terraform cannot create its own backend. The APIs are enabled by Terraform itself (`google_project_service`, with `disable_on_destroy = false` so a destroy never switches them off).

```sh
export PROJECT=<your-project-id>
export REGION=us-east1
export BUCKET=$PROJECT-mini-mos-tfstate

gcloud auth login
gcloud auth application-default login      # Terraform and Terratest use these credentials
gcloud config set project $PROJECT

# State bucket, with versioning so a bad apply can be rolled back.
gcloud storage buckets create gs://$BUCKET --location=$REGION --uniform-bucket-level-access
gcloud storage buckets update gs://$BUCKET --versioning
```

Then configure `envs/dev`:

```sh
cd infra/envs/dev
cp terraform.tfvars.example terraform.tfvars   # git-ignored; set project_id
terraform init -backend-config="bucket=$BUCKET"
```

There is no IP allow-list. The cluster has no public IP endpoint: you and Terraform (which installs Argo CD) reach it through GKE's DNS endpoint, and Google checks your `gcloud` login (IAM), not your IP. It works from any network, but your account needs `container.clusters.connect` and a Kubernetes role (project Owner or `roles/container.admin` is enough).

## 2. Apply

```sh
cd infra/envs/dev
terraform apply
```

Empty project to every Argo CD app Synced/Healthy: **13 min**, measured 2026-11-28. That breaks down as network ~1 min, cluster 3m45s, node pool 1m49s, Argo CD 2m11s, then Argo installs the platform in 4 min.

```sh
eval "$(terraform output -raw get_credentials_command)"   # kubectl now points at the cluster
```

## 3. GitHub repo variables

CI authenticates to GCP with Workload Identity Federation: no keys are stored. Set these once, from the outputs:

```sh
R=nipunasudha/mini-mos
gh variable set WIF_PROVIDER --repo $R --body "$(terraform output -raw wif_provider)"
gh variable set PUSHER_SA    --repo $R --body "$(terraform output -raw pusher_sa_email)"
gh variable set PLAN_SA      --repo $R --body "$(terraform output -raw plan_sa_email)"
gh variable set GCP_PROJECT  --repo $R --body "$PROJECT"
gh variable set GCP_REGION   --repo $R --body "$REGION"
```

These values change only if the registry module is destroyed and recreated. CI uses `PLAN_SA` only for the Terratest plan tier, which plans a throwaway copy of the stack; it never plans or reads the real environment.

## 4. Argo CD UI

```sh
kubectl -n argocd port-forward svc/argocd-server 8081:443
# user: admin   password:
kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d; echo
```

Open https://localhost:8081 (accept the self-signed certificate). Port 8081 keeps port 8080 free for the `ledger-api` port-forward used in the guided tour (section 8).

## 5. Pause when not in use (the daily default)

```sh
make infra-pause    # terraform apply -var paused=true: deletes the node pool only
make infra-up       # brings the nodes back; Argo CD and every app restart by themselves
```

Measured 2026-11-28: pause takes **~4 min** (the node pool delete). Unpause takes **~10 min** until every pod is Ready: 3 min for the node pool, then 7 min for pods to pull their images and start in dependency order. That's slower than hoped, but there's nothing to rebuild and no state is lost.

Pausing keeps the cluster, Argo CD, all the apps and the Postgres volume, and removes only the nodes. What it costs while paused:
- The zonal control plane is covered by the GKE free tier (one zonal or Autopilot cluster per billing account).
- NAT is billed per VM, so with no VMs it costs nothing.
- The 5 GB Postgres disk is about $0.50 a month.

Kafka is ephemeral, so it restarts empty; the Topic Operator recreates the topics. If another cluster on the same billing account already uses the free tier, a paused cluster costs $0.10/hour, so destroy it instead.

## 6. Destroy (end of the project, or a clean rebuild)

**Pre-destroy step (do not skip).** Deleting a GKE cluster does not delete the persistent disks that Kafka and Postgres claimed. They keep costing money, and nothing in Terraform knows about them. Remove the workloads first so Kubernetes deletes the disks:

```sh
# Stop anything that would recreate resources: root app, then the ApplicationSet, then child apps.
kubectl -n argocd delete application root --wait --timeout=5m
kubectl -n argocd delete applicationset --all --wait --timeout=5m
kubectl -n argocd delete application --all --wait --timeout=10m
# Pods and PVCs (and so their disks) live in mos.
kubectl delete namespace mos --wait --timeout=10m
kubectl get pv                      # expect: No resources found

gcloud compute disks list --filter="name~^pvc-"   # expect: empty (or only disks from other clusters)
```

If a disk is left, delete it by hand: `gcloud compute disks delete <name> --zone us-east1-b`. Only then:

```sh
make infra-down     # = terraform destroy -target=module.network in infra/envs/dev
```

`infra-down` destroys the network and everything built on it: NAT, the cluster, its nodes and Argo CD. That's everything that costs money. It keeps the registry, the WIF pool and the CI service accounts, which are free. A deleted WIF pool ID is reserved for 30 days, so destroying it daily would break the next apply. `make infra-up` brings the cluster back. To remove everything for good (end of the project), run `terraform destroy` without `-target`.

Destroy time, measured 2026-11-27: pre-destroy step **54s**, `make infra-down` **~10 min** (Argo CD 1m, node pool 3m10s, cluster 4m40s, network ~1m). After it, only the state bucket and the Artifact Registry images should remain: check `gcloud container clusters list`, `gcloud compute disks list`, `gcloud compute networks list`.

## 7. Terratest

All tests live in `infra/test/`. Each tier is a separate command; build tags stop the costly tiers from running by accident.

| Tier | Command | Needs | Cost / time |
| --- | --- | --- | --- |
| Static | `make infra-test-static` | nothing | free, ~18s locally |
| Plan | `GOOGLE_PROJECT=$PROJECT make infra-test-plan` | ADC | free, ~10s |
| Live | `GOOGLE_PROJECT=$PROJECT make infra-test-live` | ADC with apply rights | one cluster, 19m46s measured (apply ~10 min, checks ~1 min, destroy ~8 min) |
| Full stack | `cd infra/test && go test -v -count=1 -timeout 90m -tags provisioning -run TestPlatformBootstrap ./...` | same | one cluster, 35-45 min (to be measured) |

- Static: `terraform init -backend=false` + `validate` on every module, fixture and `envs/dev`, plus `terraform fmt -check -recursive`. CI runs it on every infra PR.
- Plan: asserts on the planned resources (spot pool 2-4, default pool removed, private nodes and no public endpoint, DNS endpoint on, Workload Identity, Dataplane V2, WIF condition, registry format). Creates nothing.
- Live: applies `fixtures/gke-stack` with a random name suffix, then checks the real cluster (spot nodes Ready, no external IPs, image pull through NAT, NetworkPolicy enforced, registry exists) and always destroys. Fixtures use their own local state, so `envs/dev` is never touched.
- Full stack: also installs Argo CD and the root app from `main`, waits for every Application to be Synced/Healthy, runs the pre-destroy step from section 6, destroys and checks that no PV disks are left. It doubles as a rehearsal of the guided tour and gives the timings above.

### Iterating without paying for a new cluster each time

Stages are `setup`, `validate`, `teardown`. A `SKIP_<stage>=true` environment variable skips it:

```sh
cd infra/test
export GOOGLE_PROJECT=$PROJECT
SKIP_teardown=true go test -v -timeout 60m -tags provisioning -run TestGKEStackProvisioning ./...   # build, validate, keep
SKIP_setup=true SKIP_teardown=true go test -v -timeout 60m -tags provisioning -run TestGKEStackProvisioning ./...   # re-run assertions only
SKIP_setup=true SKIP_validate=true go test -v -timeout 60m -tags provisioning -run TestGKEStackProvisioning ./...   # destroy the kept cluster
```

The saved options (including the random suffix) live in `infra/test/fixtures/<fixture>/.test-data/` (git-ignored). Do not forget the last command: a kept cluster is billed by the hour.

### Cleanup after a killed run

Go's default `-timeout` is 10 minutes and kills the test in the middle of an apply; a Ctrl-C does the same. The `defer`red destroy does not run. The fixture's state is local, in its own directory, so destroy from there with the variables Terratest saved:

```sh
cd infra/test/fixtures/gke-stack          # or fixtures/platform
V=.test-data/TerraformOptions.json
terraform init
terraform destroy \
  -var project_id=$PROJECT \
  -var suffix="$(jq -r .Vars.suffix $V)"
```

For `fixtures/platform`, run the pre-destroy step from section 6 first (against that cluster). Then confirm nothing is left in the console or with:

```sh
gcloud container clusters list
gcloud compute disks list
gcloud compute networks list
gcloud artifacts repositories list
gcloud iam service-accounts list
```

Deleted Workload Identity pools and service accounts keep their IDs reserved for 30 days. This is why fixtures add a random suffix to every name.

## 8. Guided tour

A walk through the running system on GKE. The tour itself takes about 10 minutes. Bringing a paused cluster back takes about 10 minutes more, so start with the checks below.

### Bring it up and check it

1. **Bring the cluster up.** From a paused cluster, run `make infra-up` (about 10 minutes until every pod is Ready). From nothing, run `terraform apply` in `infra/envs/dev` (about 13 minutes).
2. **Point kubectl at the cluster.**
   ```sh
   cd infra/envs/dev
   eval "$(terraform output -raw get_credentials_command)"
   ```
3. **Check that every Argo CD app is Synced and Healthy.** Right after an unpause the status can be out of date for a few minutes (see section 9), so wait until the list settles.
   ```sh
   kubectl -n argocd get applications
   ```
   Expect `root`, `strimzi-operator`, `cnpg-operator`, `kube-prometheus-stack`, `mos-kafka`, `mos-postgres`, `mos-observability`, `ledger-api`, `bank-emulator`, `bill-scheduler`, `notifier`, `observer` and `web-app`, all `Synced` and `Healthy`. Also check that nothing is stuck:
   ```sh
   kubectl get pods -A | grep -v -E 'Running|Completed'
   ```
4. **Open the five port-forwards**, each in its own terminal tab, and leave them running.
   ```sh
   kubectl -n argocd port-forward svc/argocd-server 8081:443                    # Argo CD: https://localhost:8081
   kubectl -n monitoring port-forward svc/kube-prometheus-stack-grafana 3000:80 # Grafana: http://localhost:3000
   kubectl -n mos port-forward svc/ledger-api 8080:8080                         # ledger-api: http://localhost:8080
   kubectl -n mos port-forward svc/bank-emulator 8082:8080                      # bank-emulator: http://localhost:8082
   kubectl -n mos port-forward svc/web-app 8084:8080                            # web app: http://localhost:8084
   ```
5. **Get the two passwords.** Both users are called `admin`. Each chart generates its password when it is installed, so the passwords are different after every rebuild.
   ```sh
   kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d; echo
   kubectl -n monitoring get secret kube-prometheus-stack-grafana -o jsonpath='{.data.admin-password}' | base64 -d; echo
   ```
   Log in to both and open the Grafana dashboard called "mini-MOS".
6. **Check that the dashboard moves.** In a spare terminal run `BASE_URL=http://localhost:8080 scripts/demo-traffic.sh`, watch the request rate panel climb in Grafana, then stop it with Ctrl-C.

### The tour

1. **Infrastructure.** Look at `infra/modules`, run `terraform plan` in `infra/envs/dev` (it should say no changes), and read the Terratest assertions in `infra/test/provisioning_test.go`.
2. **Argo CD.** Open the app tree. Everything is green, and the sync waves install the operators before the Kafka and Postgres resources that need them.
3. **The money flow, on screen.** Open http://localhost:8084 and sign in as the admin. Create a client, then open a second tab and sign in as that client. Deposit 2500.00 and watch the map: the deposit goes through the outbox and Kafka to `bill-scheduler`, and the phone bill goes to the bank and back. Select any part of the map to see its state, or any message to see its raw JSON. Rent and power are short until a second deposit.

   To see a payment come back, go to the client's page as the admin, set "Payments to return" to 1 before the first deposit, and deposit again afterwards to see the retry. Keep it to five tabs or fewer: each one holds a live connection, and browsers allow six to one address.
4. **The same flow in a terminal.** Follow the notifier log in one terminal and run the walk-through in another:
   ```sh
   kubectl -n mos logs deploy/notifier -f
   BASE_URL=http://localhost:8080 scripts/demo.sh
   ```
   The notifier log shows the shortfall warnings for rent and power, and after the second deposit all three bills are paid. The script creates a fresh client every time, so it is safe to repeat. If a bill stays `scheduled` after the second deposit, look at the `bill-scheduler` logs (`kubectl -n mos logs deploy/bill-scheduler`).
5. **A returned payment, with `curl`.** Tell the bank to return a client's next payment, then make a deposit for that client:
   ```sh
   curl -X PUT localhost:8082/v1/admin/returns/c-1001 -H 'Content-Type: application/json' -d '{"count":1}'
   curl -X POST localhost:8080/v1/clients/c-1001/deposits -H "Idempotency-Key: tour-$(date +%s)" -d '{"amount_cents":250000,"source":"tour"}'
   curl -s localhost:8080/v1/clients/c-1001/bills | jq
   ```
   A few seconds later one bill is `scheduled` again with `attempt` 1, and its money is back in the pot. The next deposit pays it. This needs a client that still has a bill due within 7 days; `c-1001` runs out once its bills are paid, and then any new client created through `POST /v1/admin/clients` will do.
6. **Replay every event** and see that nothing changes: `scripts/redeliver.sh k8s`.
7. **Self-healing.** Run `kubectl -n mos scale deploy/ledger-api --replicas=0`, then `kubectl -n mos get pods -w`. Argo CD puts the 2 replicas back within about a minute.
8. **The lag alert.** Start `BASE_URL=http://localhost:8080 scripts/demo-traffic.sh` in one terminal, run `scripts/scheduler.sh stop` in another, and watch the consumer lag climb in Grafana and on the web app's map, toward the `MiniMosConsumerLagHigh` alert (it fires above 20 for one minute). Then run `scripts/scheduler.sh start`, watch the lag drain, and stop the traffic with Ctrl-C.

### Run the tests against the cluster

Both end-to-end suites also run against GKE. Keep the `ledger-api`, `bank-emulator` and `web-app` port-forwards from above open, and add one for `observer`:

```sh
kubectl -n mos port-forward svc/observer 8083:8080
```

Then, from the repo root:

```sh
(cd tests/e2e && BASE_URL=http://localhost:8080 BANK_URL=http://localhost:8082 OBSERVER_URL=http://localhost:8083 \
  REDELIVER_CMD="../../scripts/redeliver.sh k8s" go test -tags e2e -count=1 -v ./...)
(cd services/web-app && npm ci && npx playwright install --only-shell chromium && WEB_URL=http://localhost:8084 npm run e2e)
```

The first takes about a minute and the second about half a minute. The first one also stops `bill-scheduler` for a moment to replay every event, then starts it again. Both create their own clients, which stay in the database afterwards. If a local stack is already using these ports, forward to other ones and change the addresses to match.

### Adding a service

`notifier` was added after the other two services by [pull request #1](https://github.com/nipunasudha/mini-mos/pull/1): a folder under `services/` and a values file under `deploy/services/`, with no change to CI, the Makefile or the chart. CI and the Makefile build Go services (with a `go.mod`), Java services (with a `pom.xml`) and Node services (with a `package.json`); another language needs its own steps in both first. Once such a pull request is merged, the ApplicationSet creates the app, CI builds and pushes the image, and CI then commits the image tag.

The new pod may show `ImagePullBackOff` for a few minutes. This is expected. Argo CD creates the app as soon as it sees the new folder, so the pod first asks for an image that CI has not pushed yet. It fixes itself once Argo CD syncs the tag commit.

### Afterwards

- To keep the cluster for later, run `make infra-pause`. It takes about 4 minutes and costs almost nothing while paused (section 5).
- To remove everything that costs money, follow the pre-destroy step in section 6, then run `make infra-down`.

## 9. Common failures and fixes

Each entry gives what you will see, one command that confirms it, and the fix. Fix things in Git, not with `kubectl apply`: Argo CD would undo a manual change.

### The six most likely

**1. An operator's CRDs are not ready yet.**
- Symptom: an Argo CD app is OutOfSync or Degraded with an error such as `no matches for kind "Kafka" in version "kafka.strimzi.io/v1"` (or `Cluster` for Postgres, `ServiceMonitor` for monitoring).
- Confirm: `kubectl get crd | grep -E 'strimzi|cnpg|monitoring.coreos'`. If a group is missing, its operator app has not finished.
- Fix: this normally sorts itself out, because the operators sit in an earlier sync wave (-3) than the things that use them (-2 to 0), and `mos-kafka`, `mos-postgres` and `mos-observability` use `SkipDryRunOnMissingResource` so a missing CRD does not fail the sync. If an app stays stuck after its operator is Healthy, force a fresh look at Git with `kubectl -n argocd annotate application <app> argocd.argoproj.io/refresh=hard`, or press Refresh and then Sync in the Argo CD UI. If waves seem to be ignored altogether, check that the health rule for Applications is present: `kubectl -n argocd get cm argocd-cm -o yaml | grep -A2 'health.argoproj.io_Application'`.

**2. A ServiceMonitor or PodMonitor is not picked up.**
- Symptom: a service is missing from the Prometheus targets page, or the Grafana panels are empty.
- Confirm: `kubectl -n monitoring port-forward svc/kube-prometheus-stack-prometheus 9090:9090`, then open http://localhost:9090/targets. Also run `kubectl -n mos get servicemonitor,podmonitor`.
- Fix: by default Prometheus only reads monitors labelled with its own Helm release. `deploy/platform/kube-prometheus-stack.yaml` turns that off (`serviceMonitorSelectorNilUsesHelmValues`, `podMonitorSelectorNilUsesHelmValues` and `ruleSelectorNilUsesHelmValues` are `false`), so check those are still `false`. A ServiceMonitor also needs a `Service` whose port is named `http` and whose labels match its selector. The Kafka exporter has no Service, which is why it has a PodMonitor.

**3. CI cannot authenticate to Google Cloud (WIF).**
- Symptom: the "Authenticate to Google Cloud" step fails, or the build is green but no image appears and no tag is committed.
- Confirm: `gh run view --log-failed --repo nipunasudha/mini-mos`, and `gh variable list --repo nipunasudha/mini-mos`.
- Fix: three things cause this.
  - The repo variables are missing or stale. Set them again as in section 3. The workflow quietly skips the push and the tag commit while `WIF_PROVIDER` is empty, which is the "green but nothing happened" case.
  - The provider only accepts tokens from one repo (`attribute_condition` in `infra/modules/registry`). If the `github_repo` Terraform variable is not exactly `owner/name`, every login is rejected. See it with `gcloud iam workload-identity-pools providers describe github-oidc --workload-identity-pool=github --location=global --format='value(attributeCondition)'`.
  - The job that logs in needs `permissions: id-token: write`. The `build` job in `services.yml` has it, so check a new workflow does too.

**4. NAT is missing, so image pulls fail.**
- Symptom: pods stay in `ImagePullBackOff`, and the failing images come from Docker Hub, Quay or GitHub (the operators, Grafana, Prometheus). Images from our own Artifact Registry still pull, because they go over Private Google Access.
- Confirm: `kubectl -n <namespace> describe pod <pod>` shows a timeout rather than "not found", and `gcloud compute routers list` then `gcloud compute routers nats list --router=<router> --region=us-east1` shows no NAT.
- Fix: run `make infra-up` (or `terraform apply` in `infra/envs/dev`) to recreate it. The Terratest live tier checks exactly this. If the error says "not found" for one of our own images, that is a different problem: the image tag has not been built yet (see "Adding a service" in section 8).

**5. A Kafka topic does not exist.**
- Symptom: `ledger-api` or `bill-scheduler` logs an unknown topic error, or no events flow.
- Confirm: `kubectl -n mos get kafkatopic` (every topic should be `READY True`), then `kubectl -n mos logs deploy/mos-kafka-entity-operator -c topic-operator --tail=50`.
- Fix: the broker has `auto.create.topics.enable: false`, so topics exist only as `KafkaTopic` files in `deploy/platform/mos-kafka/`. A topic must carry the label `strimzi.io/cluster: mos-kafka` and have the exact name the services use. Kafka storage is ephemeral, so after a pause or a broker restart the broker is empty, and the Topic Operator recreates the topics. If it has not, the entity operator pod is probably not Ready yet.

**6. Payments get no result from the bank (`MiniMosPaymentStuck`).**
- Symptom: the alert fires, and bills stay `processing`. No money is lost: it waits in `external:clearing`.
- Confirm: `kubectl -n mos get pods -l app.kubernetes.io/name=bank-emulator`, then compare the two logs. `could not send payment` in `kubectl -n mos logs deploy/ledger-api` means we cannot reach the bank. `webhook for payment ... failed` in `kubectl -n mos logs deploy/bank-emulator` means the bank cannot reach us.
- Fix: get the failing side running again. Both sides keep retrying, so the payments finish by themselves. If both pods are healthy, check that each is listed in the other's `networkPolicy.allowFrom` in `deploy/services/`. `payment refused` in the `ledger-api` log is different: the bank said no to that one payment, so retrying will not help, and the message says why. `bank sent a conflicting result` means the two sets of books disagree, so look at that payment by hand.

### The ones we actually hit

**Node pool fails with `SSD_TOTAL_GB exceeded`.**
- Symptom: `terraform apply` fails while creating the node pool on a fresh project.
- Confirm: `gcloud compute regions describe us-east1 --format=yaml | grep -B1 -A1 SSD_TOTAL_GB` shows usage at the limit.
- Fix: new projects have a small SSD quota, and GKE's default 100 GB boot disk counts against it. The node pool already asks for 50 GB `pd-standard` disks, which use the larger HDD quota. If it still fails, other disks are using the quota: list them with `gcloud compute disks list`, delete leftovers, or ask for a quota increase.

**Grafana restarts in a loop (OOMKilled).**
- Symptom: the Grafana pod keeps restarting.
- Confirm: `kubectl -n monitoring describe pod -l app.kubernetes.io/name=grafana | grep -A3 'Last State'` shows `OOMKilled`.
- Fix: Grafana needs about 300 MB while starting, and a 256Mi limit killed it. The limit in `deploy/platform/kube-prometheus-stack.yaml` is 512Mi. If it happens again, raise it there and push.

**Argo CD shows stale or wrong status right after an unpause.**
- Symptom: apps show `Unknown`, `Progressing`, `Degraded` or `OutOfSync`, for a few minutes while pods are still starting. Pods that need Kafka are not Ready, and `observer`, `mos-kafka-entity-operator` and `mos-kafka-kafka-exporter` restart a few times.
- Confirm: `kubectl get pods -A | grep -v -E 'Running|Completed'` lists pods that are still starting.
- Fix: wait. After an unpause, pods pull their images and start in order, which takes about 10 minutes. The Kafka broker is one of the last: on 2026-12-19 its pod, `mos-kafka-dual-role-0`, was created about 7.5 minutes after the nodes, and everything was Healthy about 2 minutes later. Only if an app is still wrong once its pods are Ready, hard refresh it: `kubectl -n argocd annotate application <app> argocd.argoproj.io/refresh=hard`.

**Consumer lag shows `-1`, or a negative total.**
- Symptom: a lag query returns -1 for some partitions, or a sum below zero.
- Confirm: in Prometheus, run `kafka_consumergroup_lag{consumergroup="bill-scheduler"}`. Partitions that have never had a committed offset report -1.
- Fix: nothing is broken. -1 is a marker, not a lag. The dashboard panel and the `MiniMosConsumerLagHigh` alert already filter it out with `>= 0`, so use the same filter in any new query.

**`terraform plan` wants to create `helm_release.argocd` and `helm_release.root_app` again.**
- Symptom: a plan offers "2 to add", installing Argo CD and the root app, although both are already running. `kubectl` commands may also fail.
- Confirm: `kubectl get ns` fails too. The Helm provider treats "no answer from the cluster" as "not installed" instead of reporting an error. The usual causes are an expired `gcloud` login (`gcloud auth application-default login`), an account without `container.clusters.connect`, or a cluster whose DNS endpoint is not switched on yet (the first apply after the move from IP allow-lists).
- Fix: do not apply that plan, because it would try to install Argo CD over the running one. Fix the login or switch the DNS endpoint on first. A plain apply would still show the bogus installs, because Terraform checks the cluster before the endpoint exists.
  ```sh
  cd infra/envs/dev
  terraform apply -target=module.gke.google_container_cluster.this   # turns the DNS endpoint on, in place
  terraform plan                                                       # the Helm releases no longer appear
  ```
