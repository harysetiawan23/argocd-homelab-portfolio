#!/usr/bin/env bash
# Reusable kind cluster: bring up the stack, run Chainsaw. Never touches the current context.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)

CLUSTER=${CLUSTER:-kro-catalog-test}
CTX="kind-${CLUSTER}"

for bin in kind kubectl helm chainsaw; do
  command -v "$bin" >/dev/null || { echo "missing tool: $bin" >&2; exit 1; }
done

cleanup() { [ "${KEEP_CLUSTER:-1}" = 1 ] || kind delete cluster --name "$CLUSTER"; }
trap cleanup EXIT

CLUSTER=$CLUSTER "$root/hack/cluster-up.sh"

for ex in "$root"/catalog/*/example.yaml; do
  [ -e "$ex" ] || continue
  kubectl --context "$CTX" apply --dry-run=server -f "$ex"
done

if [ -n "$(find "$root/catalog" -path "*/e2e/*" -name chainsaw-test.yaml -print -quit)" ]; then
  chainsaw test "$root/catalog" --kube-context "$CTX" --config "$root/chainsaw-config.yaml"
else
  echo "no Chainsaw tests under $root/catalog/*/e2e, skipping"
fi
