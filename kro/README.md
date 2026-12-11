# kro template catalog

Reusable Kubernetes workload blueprints built as [kro](https://kro.run) ResourceGraphDefinitions (RGDs). Each RGD adds a Kubernetes kind; an instance describes the workload and kro reconciles its resources.

## Templates

| Template | Kind | Creates | Instance file |
|---|---|---|---|
| [webservice-app](catalog/webservice-app/README.md) | `WebserviceApp` | GitHub repo from `template-webservice` (Crossplane) + ApplicationSet for previews, QA, production | `application/webservice-app/<app>/instance.yaml` |
| [webservice](catalog/webservice/README.md) | `Webservice` | Argo Rollout + stable/canary Services; optional HPA, HTTPRoutes (one per gateway), Ingress, PDB, PodMonitor, ConfigMap | `application/webservice/<app>/instance.yaml` |
| [worker](catalog/worker/README.md) | `Worker` | Argo Rollout (canary, no Services); optional HPA or KEDA ScaledObject | `application/worker/<app>/instance.yaml` |
| [scheduled-job](catalog/scheduled-job/README.md) | `ScheduledJob` | `batch/v1` CronJob | `application/cronjob/<app>/instance.yaml` |
| [batch-job](catalog/batch-job/README.md) | `BatchJob` | `batch/v1` Job, re-run by changing `spec.run` | `application/job/<app>/instance.yaml` |
| [external-app](catalog/external-app/README.md) | `ExternalApp` | Argo CD Application for a repo that holds its own manifests | `application/<app>/instance.yaml` (namespace `argocd`, deployed by `kro-projects`) |

All kinds are `kro.run/v1alpha1`. Workload templates have no `secret` or `imageUpdater` field: secrets come from External Secrets via `envFrom`, and image bumps are PRs to `instance.yaml` (Image Updater only works on Helm and Kustomize Applications). The four workload templates share the same fields for `image`, `command`, `args`, `env`, `envFrom`, `resources`, `imagePullSecrets` and `configMap`, so moving an app between them is mostly copy and paste.

## Using a template

1. Copy the template's `example.yaml` to the instance path from the table, e.g. `application/worker/my-worker/instance.yaml`.
2. Change `metadata.name`, the image and whatever the template README lists.
3. Merge to `master`.

The `kro-instances` ApplicationSet picks up every `instance.yaml` under those paths and creates the Argo CD Application `<folder>-kro` in project `homelab-service`. The namespace is the folder name, unless the instance sets `metadata.namespace`. Namespaces get the `ghcr-pull-secret: "true"` label, so Kyverno copies `ghcr-login` into them.

A folder holds either an `instance.yaml` (kro) or a `values-homelab.yaml` (Helm base chart), never both.

## Deployment integration

This snapshot contains the RGDs, examples, render tests, and local behavior tests. Cluster-specific kro installation, Argo CD ApplicationSets, health checks, and application values are intentionally kept outside this portfolio copy. An RGD's name and schema are part of its API; renaming or deleting one requires a migration plan for its instances.

## Layout

```
kro/
  catalog/<template>/
    rgd.yaml                 the ResourceGraphDefinition
    README.md                schema, defaults, what it creates
    example.yaml             valid instance, rendered by the tests
    testdata/cases/*.yaml    render test inputs
    testdata/golden/*.yaml   expected render output
    e2e/<test>/              Chainsaw tests
  render/                    Go module: offline renderer and tests
  hack/                      kind cluster, e2e runner, pinned versions
  chainsaw-config.yaml       shared Chainsaw timeouts
```

## Tests

### Render tests (no cluster)

```bash
cd kro/render && go test -count=1 ./...
```

The tests evaluate each RGD offline with cel-go, render every case under `testdata/cases/` and compare it with `testdata/golden/`. They also lint each RGD, render every `example.yaml`, and require each `includeWhen` resource to be rendered by one case and skipped by another. After an intended change, regenerate goldens and review the diff:

```bash
cd kro/render && UPDATE_GOLDEN=1 go test -count=1 ./...
```

Always pass `-count=1`: Go's test cache does not see changes outside `render/`. The render tests do not run kro's own type checks; that needs a cluster.

### Behaviour tests (kind)

```bash
kro/hack/e2e.sh
```

Needs `kind`, `kubectl`, `helm` and `chainsaw`. The script creates or reuses the `kind-kro-catalog-test` cluster, installs kro and required CRDs, applies every RGD, dry-runs each `example.yaml`, and runs Chainsaw tests under `catalog/*/e2e/`. Set `KEEP_CLUSTER=0` to delete the cluster afterwards. Versions are pinned in [`hack/versions.env`](hack/versions.env).

## Adding a template

1. Create `kro/catalog/<name>/` with `rgd.yaml`, `README.md`, `example.yaml`.
2. Add at least a `default` and a `full` case under `testdata/cases/`, then run `UPDATE_GOLDEN=1 go test -count=1 ./...` in `kro/render` and review the goldens.
3. Add the template's expected resource ids to `TestEveryWorkloadRGDOffersReleaseControls` in `render/rgds_test.go`.
4. Add a Chainsaw test under `e2e/<test>/`. If the RGD emits a new CRD, install it in `hack/cluster-up.sh`.
5. Update the host repository's deployment discovery configuration if the new kind needs a new instance path.
6. Add a row to the table above.
