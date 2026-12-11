#!/usr/bin/env bash
# Create a kind cluster (CLUSTER, default: debug) and install kro plus the CRDs/controllers
# the RGDs emit, then apply every kro/catalog/*/rgd.yaml. Idempotent. Never changes the current kube context.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
set -a
# versions.env only sets variables; nothing for shellcheck to follow
# shellcheck disable=SC1091
. "$root/hack/versions.env"
set +a

CLUSTER=${CLUSTER:-debug}
CTX="kind-${CLUSTER}"

for bin in kind kubectl helm; do
  command -v "$bin" >/dev/null || { echo "missing tool: $bin" >&2; exit 1; }
done

kc() { kubectl --context "$CTX" "$@"; }
hm() { helm --kube-context "$CTX" "$@"; }

prev_ctx=$(kubectl config current-context 2>/dev/null || true)
if kind get clusters | grep -qx "$CLUSTER"; then
  # The cluster survives a devcontainer rebuild but its kubeconfig entry does not
  kind export kubeconfig --name "$CLUSTER"
else
  kind create cluster --name "$CLUSTER"
fi
# kind create/export switch the current context; put it back
[ -z "$prev_ctx" ] || kubectl config use-context "$prev_ctx" >/dev/null

hm upgrade --install kro oci://registry.k8s.io/kro/charts/kro \
  --namespace kro --create-namespace --version "$KRO_VERSION" --wait
hm repo add argo https://argoproj.github.io/argo-helm --force-update
hm upgrade --install argo-rollouts argo/argo-rollouts \
  --namespace argocd --create-namespace --version "$ROLLOUTS_CHART_VERSION" --wait
kc apply --server-side -f "https://github.com/kubernetes-sigs/gateway-api/releases/download/${GATEWAY_API_VERSION}/standard-install.yaml"
kc apply --server-side -f "https://raw.githubusercontent.com/prometheus-operator/prometheus-operator/${PROM_OPERATOR_VERSION}/example/prometheus-operator-crd/monitoring.coreos.com_podmonitors.yaml"
argocd_crds="https://raw.githubusercontent.com/argoproj/argo-cd/${ARGOCD_VERSION}/manifests/crds"
for crd in application appproject applicationset; do
  kc apply --server-side --force-conflicts -f "$argocd_crds/${crd}-crd.yaml"
done
# CRDs only, no Crossplane: kro needs them to accept the RGD; nothing reconciles them here
github_crds="https://raw.githubusercontent.com/crossplane-contrib/provider-upjet-github/${PROVIDER_GITHUB_VERSION}/package/crds"
for crd in repositories issuelabels environments repositoryfiles branchprotections; do
  kc apply --server-side -f "$github_crds/repo.github.upbound.io_${crd}.yaml"
done
# CRDs only, no KEDA operator: the Worker RGD emits ScaledObjects
kc apply --server-side -f "https://github.com/kedacore/keda/releases/download/v${KEDA_VERSION}/keda-${KEDA_VERSION}-crds.yaml"

rgds=("$root"/catalog/*/rgd.yaml)
if [ -e "${rgds[0]}" ]; then
  rgd_args=()
  for f in "${rgds[@]}"; do rgd_args+=(-f "$f"); done
  kc apply --dry-run=server "${rgd_args[@]}"
  kc apply "${rgd_args[@]}"
  kc wait --for=jsonpath='{.status.state}'=Active "${rgd_args[@]}" --timeout=120s
else
  echo "no RGDs in $root/catalog, skipping apply"
fi
