#!/bin/bash
set -e

echo "🔍 Validating Helm charts..."

# Find all directories containing Chart.yaml.
# kubernetes/<component>/Chart.yaml is metadata-only (read by the platform ApplicationSet), not a renderable chart.
CHARTS=$(find . -name "Chart.yaml" -not -path "./node_modules/*" -not -path "./kubernetes/*" -exec dirname {} \;)

for chart in $CHARTS; do
  echo "  📦 Checking chart: $chart"

  # Use ci-values.yaml for charts that require values to render (e.g. mandatory fields).
  CI_VALUES=""
  if [ -f "$chart/ci-values.yaml" ]; then
    CI_VALUES="-f $chart/ci-values.yaml"
  fi

  helm template $CI_VALUES "$chart" > /dev/null
  helm lint $CI_VALUES "$chart"
done

echo "✅ All charts validated successfully!"
