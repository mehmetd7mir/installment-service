# installment-service

A small buy-now-pay-later backend. A customer places an order, the amount is split into 4 installments, and each installment can be paid once. Late installments are marked as overdue by a scheduled job.

Written in Go with Postgres. It runs in Docker, on Kubernetes (kind locally, k3s on AWS), is built and tested by GitHub Actions, and is monitored with Prometheus and Grafana.

![Grafana dashboard](docs/grafana-dashboard.png)

## How it works

```mermaid
flowchart LR
  client[Client] --> svc[Service / Ingress]
  svc --> api[API pods x2]
  api --> pg[(Postgres)]
  cron[CronJob overdue, every 5 min] --> pg
  prom[Prometheus] -- scrape /metrics --> api
  graf[Grafana] --> prom
```

Rules:

- Money is an integer number of cents, never a float. The minimum amount is 4 cents.
- An order is split into 4 installments. The remainder goes to the first one: 1001 becomes 251, 250, 250, 250.
- Due dates are today, +14, +28 and +42 days.
- Installment status: `pending`, `paid`, `overdue`. Order status: `active`, `completed`.
- Paying is idempotent. Paying the same installment twice returns 409.
- The `overdue` command marks `pending` installments with a due date before today as `overdue`. An overdue installment can still be paid.

## API

| Method | Path | Answer |
|---|---|---|
| POST | `/orders` | 201 with the order and its installments, 400 for bad input |
| GET | `/orders/{id}` | 200, 404 if unknown, 400 if the id is not a UUID |
| GET | `/customers/{id}/orders` | 200 with `{"orders": [...]}` |
| POST | `/installments/{id}/pay` | 200 paid now, 404 unknown, 409 already paid |
| GET | `/healthz` | 200 if the process is alive (liveness) |
| GET | `/readyz` | 200 if the database answers, otherwise 503 (readiness) |
| GET | `/metrics` | Prometheus metrics |

Errors are JSON: `{"error": "message"}`.

```bash
curl -X POST localhost:8080/orders \
  -d '{"customer_id":"c1","amount_cents":1001,"currency":"USD"}'
```

## Stack

- Go (standard library `net/http`), `pgx`, `log/slog` with JSON logs, `prometheus/client_golang`
- Postgres 17 with SQL migrations (`golang-migrate`)
- Docker: multi-stage build, distroless `nonroot` image, amd64 and arm64
- Kubernetes: Helm chart, migration job as a Helm hook, CronJob, probes, resource limits
- GitHub Actions: lint, tests against a Postgres service container, image pushed to ghcr.io
- Terraform: one EC2 instance with k3s, security group
- Prometheus and Grafana: request metrics, p95 latency, error-rate alert

## Layout

```
cmd/api            the HTTP service
cmd/overdue        one-shot command run by the CronJob
internal/installment   rules: split, due dates, models
internal/store         all SQL (pgx)
internal/httpapi       handlers, metrics, logging
migrations/        SQL migrations
deploy/helm        Helm chart (values-local.yaml, values-aws.yaml)
deploy/k8s         Postgres StatefulSet, namespace and plain manifests
deploy/monitoring  Prometheus, Grafana, dashboard JSON
infra/terraform    AWS server with k3s
docs/              dashboard screenshot
```

## Run locally

Needs Go, Docker and `golang-migrate`.

```bash
docker compose up -d postgres
export DATABASE_URL="postgres://installment:devpassword@localhost:5433/installment?sslmode=disable"
migrate -path migrations -database "$DATABASE_URL" up
go run ./cmd/api
```

Postgres is published on port 5433 so it does not clash with a Postgres that may already run on 5432.

Tests. The database tests are skipped when `TEST_DATABASE_URL` is not set:

```bash
go test ./...
TEST_DATABASE_URL="$DATABASE_URL" go test -race ./...
```

## Deploy on kind

```bash
kind create cluster --name installment
docker build -t installment-service:dev .
kind load docker-image installment-service:dev --name installment

kubectl apply -f deploy/k8s/00-namespace.yaml
kubectl -n installment create secret generic postgres-secret \
  --from-literal=POSTGRES_PASSWORD='<password>'
kubectl apply -f deploy/k8s/postgres.yaml
kubectl -n installment create configmap migrations --from-file=migrations/

helm upgrade --install installment ./deploy/helm/installment \
  -f deploy/helm/installment/values-local.yaml -n installment
```

The migration job runs as a Helm hook before every install and upgrade. The secret is created by hand and is never committed.

Monitoring:

```bash
kubectl apply -f deploy/monitoring/00-namespace.yaml
kubectl -n monitoring create configmap grafana-dashboards --from-file=deploy/monitoring/dashboard.json
kubectl apply -f deploy/monitoring/prometheus.yaml -f deploy/monitoring/grafana.yaml
kubectl -n monitoring port-forward svc/grafana 3000:3000   # http://localhost:3000/d/installment
```

## Deploy on AWS

Region `eu-north-1`, one `t4g.small` instance. Ports 22 and 6443 are open only to your IP, port 80 to everyone.

```bash
cd infra/terraform
echo 'my_ip = "<your public ip>/32"' > terraform.tfvars   # git-ignored
terraform init
terraform apply
```

k3s is installed on first boot. Copy its kubeconfig and replace `127.0.0.1` with the public IP, create the secret and the `migrations` ConfigMap as above, install Postgres, then install the chart with the image from ghcr.io:

```bash
helm upgrade --install installment ./deploy/helm/installment \
  -f deploy/helm/installment/values-aws.yaml \
  --set image.tag=<commit sha> -n installment
```

Remove everything when done: `terraform destroy`.

## CI

Every pull request and every push to `main` runs:

1. `golangci-lint`
2. migrations and `go test -race ./...` against a real Postgres (service container)
3. a multi-arch image build. On `main` the image is pushed to `ghcr.io/mehmetd7mir/installment-service` tagged with the commit sha and `latest`.

## Metrics

- `http_requests_total{method, route, status}`
- `http_request_duration_seconds` (histogram)
- `installments_paid_total`

The `route` label is the route pattern (`GET /orders/{id}`), not the real path, to keep the number of series small. The alert `HighErrorRate` fires when more than 5% of requests are 5xx for 2 minutes.

## What was tested

- Unit tests for the split and due-date rules, handler tests with a fake store, integration tests against Postgres (including parallel payments of the same installment and of all installments of one order).
- On kind: a release with a missing image tag left the old pods serving and `helm rollback` restored the previous release. Deleting an API pod caused no gap, the Service always had a ready pod. Stopping Postgres turned `/readyz` to 503 without restarting the API, and the service recovered when Postgres came back.
- On AWS: install with Terraform and Helm, requests over the internet, the overdue CronJob.

## Design decisions and limits

- Payment uses one conditional `UPDATE ... WHERE status <> 'paid'`. When the last installment is paid, the order row is locked first so parallel payments cannot leave the order active.
- Overdue marking is a separate command and not a loop inside the API, so several API pods never do the same work and a slow job cannot slow the API.
- Postgres runs in the cluster for learning. In production a managed database would be used.
- There is no authentication, no pagination, and Postgres has no backups.
- When the database is down, the pods become not ready and receive no traffic, so the application's own 5xx counter may not rise and `HighErrorRate` can stay quiet. A real setup also needs an alert on the number of ready pods.
- Prometheus keeps its data in an `emptyDir`, so history is lost when the pod restarts.
- Node failure and load behaviour were not tested.
