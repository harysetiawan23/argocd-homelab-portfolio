#!/usr/bin/env bash
set -euo pipefail

if [ -z "${REMOTE_CONTAINERS:-}${CODESPACES:-}" ]; then
  echo "environment-ready: not inside the devcontainer, skipping" >&2
  exit 0
fi

for bin in docker kind kubectl helm chainsaw; do
  command -v "$bin" >/dev/null || {
    echo "environment-ready: missing tool: $bin (run .devcontainer/kro/post-create.sh)" >&2
    exit 1
  }
done

docker info >/dev/null 2>&1 || {
  echo "environment-ready: Docker daemon is not active" >&2
  exit 1
}

# Capture first: with pipefail, grep -q exiting early can SIGPIPE kind and fail the check.
clusters=$(kind get clusters 2>/dev/null)
grep -qx debug <<<"$clusters" || {
  echo "environment-ready: kind-debug cluster is missing (run .devcontainer/kro/post-start.sh)" >&2
  exit 1
}

kubectl --context kind-debug wait --for=condition=Ready nodes --all --timeout=5s >/dev/null || {
  echo "environment-ready: kind-debug cluster is not Ready (run .devcontainer/kro/post-start.sh)" >&2
  exit 1
}

kubectl --context kind-debug -n kro rollout status deployment/kro --timeout=30s >/dev/null || {
  echo "environment-ready: kro controller is not ready (run kro/hack/cluster-up.sh)" >&2
  exit 1
}

root=$(cd "$(dirname "$0")/.." && pwd)
for f in "$root"/catalog/*/rgd.yaml; do
  [ -e "$f" ] || continue
  if ! kubectl --context kind-debug wait --for=jsonpath='{.status.state}'=Active -f "$f" --timeout=30s >/dev/null; then
    echo "environment-ready: $(basename "$(dirname "$f")") ResourceGraphDefinition is not Active (run kro/hack/cluster-up.sh)" >&2
    kubectl --context kind-debug get -f "$f" \
      -o jsonpath='state={.status.state}{"\n"}{range .status.conditions[*]}{.type}={.status} reason={.reason}: {.message}{"\n"}{end}' >&2 || true
    exit 1
  fi
done
