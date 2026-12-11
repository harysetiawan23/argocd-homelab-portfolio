# BatchJob

A one-off `batch/v1` Job, such as a migration or a backfill. Change `spec.run` to run it again.

- Kind: `BatchJob` (`kro.run/v1alpha1`). Not `Job`, so `kubectl get jobs` still means `batch/v1`.
- RGD: [`rgd.yaml`](rgd.yaml)
- Instance file: `application/job/<app>/instance.yaml` (namespace = folder name)

## Quick start

```yaml
apiVersion: kro.run/v1alpha1
kind: BatchJob
metadata:
  name: example-migrate
spec:
  image:
    repository: ghcr.io/hary-devops/example-migrate
    tag: v1.0.0
  imagePullSecrets:
    - name: ghcr-login
  run: "1"
  args: ["up"]
```

## Running again

A Job's pod template cannot be changed after it is created, so the Job is named `<name>-<run>`. To run again, change `run` (a counter, a date, a ticket id) in the same commit as any other change:

```yaml
spec:
  image:
    tag: v1.1.0
  run: "2"
```

kro then creates `example-migrate-2` and prunes `example-migrate-1`, since it is no longer in the graph. Re-syncing with the same `run` does nothing.

The Job has no `ttlSecondsAfterFinished`: if the TTL controller deleted a finished Job, kro would create it again and the work would run twice. A finished Job stays until the next `run` or until the instance is deleted.

## What it creates

| Resource | Name | Created when |
|---|---|---|
| Job | `<name>-<run>` | always |
| ConfigMap | `<name>` | `configMap.enabled` |

Status: `jobName`, `succeeded`, `failed`.

## Spec

```yaml
spec:
  image:
    repository: ghcr.io/org/job # required
    tag: v1.0.0 # required
    pullPolicy: IfNotPresent
  run: "1" # Job name suffix; change to run again
  command: []
  args: []
  resources: {}
  env: []
  envFrom: []
  imagePullSecrets: []
  job:
    backoffLimit: 0
    restartPolicy: Never # Never | OnFailure
  configMap:
    enabled: false
    data: {}
```

## Secrets

There is no `secret` field: anything in `instance.yaml` ends up in git. Create the Secret with an ExternalSecret from OpenBao (see the `openbao` skill) in the app namespace and load it with `envFrom`:

```yaml
envFrom:
  - secretRef:
      name: <app>-env # created by External Secrets
```

Image updates for kro instances go through a PR that changes `image.tag` in `instance.yaml`. Image Updater is not wired in: it only updates Helm and Kustomize Applications, and instances are plain directory Applications.

## Tests

- Render cases: [`testdata/cases/`](testdata/cases/)
- Chainsaw: [`e2e/`](e2e/) (first run completes, bumping `run` starts a new Job and prunes the old one)
