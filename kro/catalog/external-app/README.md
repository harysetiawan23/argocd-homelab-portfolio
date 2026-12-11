# ExternalApp

Registers a repository that holds its own manifests as an Argo CD Application. Use it when an app's chart or YAML is maintained with that app.

- Kind: `ExternalApp` (`kro.run/v1alpha1`)
- RGD: [`rgd.yaml`](rgd.yaml)
- Instance file: `application/<name>/instance.yaml`, `metadata.namespace: argocd`

## Quick start

```yaml
apiVersion: kro.run/v1alpha1
kind: ExternalApp
metadata:
  name: example-app
  namespace: argocd
spec:
  repoURL: https://github.com/example-org/example-app.git
  path: deploy/chart
```

## What it creates

| Resource              | Name     | Namespace           | Created when |
| --------------------- | -------- | ------------------- | ------------ |
| Argo CD `Application` | `<name>` | instance namespace  | always       |

The Application syncs automatically with prune (`selfHeal: false` so Argo Rollouts rollbacks are not reverted), uses `ServerSideApply=true`, and has the resources finalizer, so deleting the instance deletes what the repo deployed.

## Spec

```yaml
spec:
  repoURL: git@github.com:org/repo.git # required; Argo CD needs credentials for it
  path: deploy/chart # required; folder inside the repo
  targetRevision: main
  project: default
  destinationNamespace: default
```

## Status

`status.sync` and `status.health` copy the Application's sync and health status.

## How it is deployed

The host cluster's deployment controller applies these instances as Argo CD Applications. That controller configuration is intentionally omitted from this portfolio snapshot.

## Adopting an existing Application

Name the instance after the Application. First remove its finalizer in Git and let it sync (a `kubectl patch` is reverted by a self-healing parent), then delete the old definition. Removing it then deletes only the Application object; kro recreates it with the same spec and the workloads keep running.
