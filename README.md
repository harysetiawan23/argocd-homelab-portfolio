# Kubernetes Workload Platform

A portfolio snapshot of reusable Kubernetes workload patterns built with kro ResourceGraphDefinitions and Helm charts. It includes template definitions and tests, not a live cluster's bootstrap configuration or application values.

## kro template catalog

Each guide describes a template's schema and behavior; each example shows an instance.

| Template | Kind | Guide | Example |
|---|---|---|---|
| webservice-app | `WebserviceApp` | [README](kro/catalog/webservice-app/README.md) | [example.yaml](kro/catalog/webservice-app/example.yaml) |
| webservice | `Webservice` | [README](kro/catalog/webservice/README.md) | [example.yaml](kro/catalog/webservice/example.yaml) |
| worker | `Worker` | [README](kro/catalog/worker/README.md) | [example.yaml](kro/catalog/worker/example.yaml) |
| scheduled-job | `ScheduledJob` | [README](kro/catalog/scheduled-job/README.md) | [example.yaml](kro/catalog/scheduled-job/example.yaml) |
| batch-job | `BatchJob` | [README](kro/catalog/batch-job/README.md) | [example.yaml](kro/catalog/batch-job/example.yaml) |
| external-app | `ExternalApp` | [README](kro/catalog/external-app/README.md) | [example.yaml](kro/catalog/external-app/example.yaml) |

See the [kro catalog guide](kro/README.md) for the render tests and contribution workflow.

## Shared Helm charts

- [base-webservice](helm/chart/base-webservice/values.yaml)
- [base-worker](helm/chart/base-worker/values.yaml)
- [base-cronjob](helm/chart/base-cronjob/values.yaml)
- [base-app-platform](helm/chart/base-app-platform/values.yaml)

## Security boundary

This snapshot omits live cluster configuration and environment-specific application values. Hostnames in examples use reserved sample domains. Supply deployment-specific values outside this snapshot, and load credentials from a secret manager rather than committing them to Git.

GitHub Actions runs Gitleaks on repository history. Review its result before making this snapshot public; don't suppress unverified findings.

## Validation

Validate the included Helm charts:

```bash
bash scripts/validate-charts.sh
```

Run kro render tests without a cluster:

```bash
cd kro/render && go test -count=1 ./...
```

Run kro behavior tests on a local kind cluster:

```bash
kro/hack/e2e.sh
```
