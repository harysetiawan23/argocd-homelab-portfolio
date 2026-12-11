# WebserviceApp

Creates a GitHub repository from a configured template through Crossplane, plus an Argo CD ApplicationSet for preview, QA, and production environments.

- Kind: `WebserviceApp` (`kro.run/v1alpha1`)
- RGD: [`rgd.yaml`](rgd.yaml)
- Instance file: `application/webservice-app/<app>/instance.yaml`

## Quick start

```yaml
apiVersion: kro.run/v1alpha1
kind: WebserviceApp
metadata:
  name: example-api # also the repository name
spec:
  github:
    description: Example API created from template-webservice
  production:
    enabled: false # set true after the first promotion PR has merged
```

## What it creates

On GitHub (through `provider-upjet-github`):

| Resource | Notes |
|---|---|
| Repository `<app>` | From the template repo, archived on delete by default |
| IssueLabels | Only the `preview` label; GitHub's default labels are removed |
| Environment `production` | Required reviewers from `github.productionReviewers` |
| BranchProtection on `main` | When `github.branchProtection.enabled` |
| RepositoryFiles | `deploy/environments/common.json`, `deploy/argocd/previews.yaml`, `deploy/argocd/production.yaml`, written once and never updated |

In Argo CD, in the `argocd` namespace: an AppProject `<app>` that limits the generated Applications to their own repository, namespaces and workload kinds, and one ApplicationSet `<app>`.

Every environment is the same Application template: `charts/api` from `main`, then `deploy/environments/common.json`, then the optional `deploy/environments/<profile>.json`. An environment only adds its identity:

| Environment | Generated when | Profile | Image | Hostname |
|---|---|---|---|---|
| `pr-<n>` | a pull request has the `preview` label | `preview` | `<version>-snapshot.pr.<n>.<sha8>` | `pr-<n>.<app>.<baseDomain>` |
| `qa` | always, following the head of `main` | `qa` | `sha-<main head>` | `qa.<app>.<baseDomain>` |
| `production` | `production.enabled: true` | `production` | digest in `production.json` | `production.hostname`, default `<app>.<baseDomain>` |

Each environment is the Application `<app>-<environment>`, deployed as the Helm release of the same name into the namespace of the same name. Previews and QA are deleted with their resources. Production has no finalizer and no pruning, so removing it leaves the workload running.

## Spec

| Field | Default | Description |
|---|---|---|
| `version` | `0.1.0` | Stable version from the repo's `VERSION` file; preview tags start with it |
| `baseDomain` | `example.test` | Base for preview and QA hostnames |
| `imagePullSecret` | `ghcr-login` | Pull Secret listed in `common.json` |
| `github.owner` | `example-org` | Repository owner |
| `github.description` | `""` | Repository description |
| `github.private` | `true` | Private or public repository |
| `github.templateOwner` | `example-org` | Template repository owner |
| `github.templateRepository` | `template-webservice` | Template repository name |
| `github.archiveOnDestroy` | `true` | Archive instead of delete when the instance is deleted |
| `github.providerConfig` | `default` | Crossplane ProviderConfig |
| `github.productionReviewers` | `[]` | Numeric GitHub user ids that approve `production` (paid plan on private repos) |
| `github.branchProtection.enabled` | `true` | Protect `main` |
| `github.branchProtection.requiredApprovingReviewCount` | `0` | Required approvals |
| `github.branchProtection.requiredStatusChecks` | `[]` | Status check names, e.g. `[validate-and-build]` |
| `argocd.namespace` | `argocd` | Namespace of the ApplicationSet |
| `argocd.repoProtocol` | `ssh` | `ssh` or `https`, must match Argo CD's repository credentials |
| `argocd.githubTokenSecret` | `github-preview-token` | Secret with key `token` for the PR and SCM generators |
| `argocd.requeueAfterSeconds` | `60` | Generator polling interval |
| `routing.gatewayName` | `example-gateway-public` | Gateway in the initial `common.json` |
| `routing.gatewayNamespace` | `example-gateway-system` | Gateway namespace |
| `routing.httpsEnabled` | `false` | Use the HTTPS listener |
| `previews.label` | `preview` | PR label that creates a preview |
| `production.enabled` | `false` | Generate the production Application |
| `production.hostname` | `""` | Empty means `<app>.<baseDomain>` |

Status: `repositoryURL`.

## Integration requirements

The host cluster must provide the Crossplane GitHub provider, Argo CD, registry access, and environment-specific routing. Configure provider credentials through the cluster's secret-management system; do not commit token values. This portfolio snapshot omits that cluster configuration.

## Tests

- Render cases: [`testdata/cases/`](testdata/cases/)
- Chainsaw: [`e2e/`](e2e/). Crossplane does not run in the test cluster, so the test marks the Repository `Ready` by hand and checks that kro creates the rest.
