# ScheduledJob

A `batch/v1` CronJob that runs a container on a cron schedule.

- Kind: `ScheduledJob` (`kro.run/v1alpha1`). Not `CronJob`, so `kubectl get cronjobs` still means `batch/v1`.
- RGD: [`rgd.yaml`](rgd.yaml)
- Instance file: `application/cronjob/<app>/instance.yaml` (namespace = folder name)

## Quick start

```yaml
apiVersion: kro.run/v1alpha1
kind: ScheduledJob
metadata:
  name: example-sync
spec:
  image:
    repository: ghcr.io/hary-devops/example-sync
    tag: v1.0.0
  imagePullSecrets:
    - name: ghcr-login
  schedule: "0 2 * * *"
  concurrencyPolicy: Forbid
  args: ["--full"]
```

## What it creates

| Resource  | Name     | Created when        |
| --------- | -------- | ------------------- |
| CronJob   | `<name>` | always              |
| ConfigMap | `<name>` | `configMap.enabled` |

## Spec

```yaml
spec:
  image:
    repository: ghcr.io/org/job # required
    tag: v1.0.0 # required
    pullPolicy: IfNotPresent
  schedule: "0 * * * *" # required, cron expression
  timeZone: Etc/UTC # IANA name, e.g. Asia/Singapore
  suspend: false
  concurrencyPolicy: Allow # Allow | Forbid | Replace
  successfulJobsHistoryLimit: 3
  failedJobsHistoryLimit: 1
  command: []
  args: []
  resources: {}
  env: []
  envFrom: []
  imagePullSecrets: []
  job:
    backoffLimit: 0
    restartPolicy: OnFailure # OnFailure | Never
    ttlSecondsAfterFinished: 300
    activeDeadlineSeconds: 0 # 0 = no deadline
  configMap:
    enabled: false
    data: {}
```

To run it once by hand: `kubectl -n <ns> create job --from=cronjob/<name> <name>-manual`.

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
- Chainsaw: [`e2e/`](e2e/) (suspended schedule)
