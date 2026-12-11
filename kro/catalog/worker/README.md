# Worker

A background process (queue consumer, poller) deployed as an Argo Rollout with no Services. Scale it with an HPA on CPU or with a KEDA ScaledObject on an external signal such as queue lag.

- Kind: `Worker` (`kro.run/v1alpha1`)
- RGD: [`rgd.yaml`](rgd.yaml)
- Instance file: `application/worker/<app>/instance.yaml` (namespace = folder name)

## Quick start

```yaml
apiVersion: kro.run/v1alpha1
kind: Worker
metadata:
  name: example-consumer
spec:
  image:
    repository: ghcr.io/hary-devops/example-consumer
    tag: v1.0.0
  imagePullSecrets:
    - name: ghcr-login
  healthCheck:
    enabled: false # the process has no HTTP endpoint
  keda:
    enabled: true
    minReplicaCount: 0
    maxReplicaCount: 3
    triggers:
      - type: kafka
        metadata:
          bootstrapServers: kafka.kafka.svc:9092
          consumerGroup: example-consumer
          topic: example
          lagThreshold: "50"
```

## What it creates

| Resource | Name | Created when |
|---|---|---|
| Rollout (canary) | `<name>` | always |
| HorizontalPodAutoscaler | `<name>` | `hpa.enabled` |
| KEDA ScaledObject | `<name>` | `keda.enabled` |
| PodMonitor | `<name>` | `metrics.enabled` and `metrics.podMonitor.enabled` |
| AnalysisTemplate | `<name>-success-rate` | `metrics.enabled` and `metrics.analysis.enabled` |
| ConfigMap | `<name>` | `configMap.enabled` |

The canary has no traffic routing: each `setWeight` step sets the share of pods running the new version. There is no blueGreen, since it needs an active Service.

When `hpa.enabled` and `keda.enabled` are both true, only the ScaledObject is created. KEDA makes its own HPA for the Rollout, so a second HPA would fight it over the replica count.

## Spec

```yaml
spec:
  image:
    repository: ghcr.io/org/worker # required
    tag: v1.0.0 # required
    pullPolicy: IfNotPresent
  replicas: 1
  port: 8080 # container port named `http`, used by the probes
  resources: {}
  command: []
  args: []
  env: []
  envFrom: []
  imagePullSecrets: []
  resourceAnnotations: {} # on the Rollout, e.g. Reloader's secret.reloader.stakater.com/reload
  healthCheck:
    enabled: true # false removes both probes
    path: /healthz
    initialDelaySeconds: 10
    periodSeconds: 15
    timeoutSeconds: 5
    failureThreshold: 3
  rollout:
    steps: [{setWeight: 20}, {pause: {duration: 10s}}]
    maxSurge: 25%
    maxUnavailable: 25%
    revisionHistoryLimit: 3
  hpa:
    enabled: false
    minReplicas: 1
    maxReplicas: 5
    targetCPUUtilization: 80
  keda:
    enabled: false
    minReplicaCount: 1 # 0 scales to zero when idle
    maxReplicaCount: 5
    pollingInterval: 30
    cooldownPeriod: 300
    triggers: [] # KEDA triggers: [{type, metadata, authenticationRef?}]
  metrics:
    enabled: true
    podMonitor:
      enabled: false
      portName: metrics
      path: /metrics
      interval: 30s
    analysis:
      enabled: false
      prometheusAddress: http://prometheus.monitoring.svc:9090
      query: ""
      successCondition: result[0] >= 0.95
      interval: 30s
      count: 5
    clusterAnalysis:
      enabled: false
      startingStep: 1
      podHealth: true # rollout-pod-health ClusterAnalysisTemplate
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

## Known limits

- `replicas` is still written to the Rollout when a scaler is enabled, so kro and the HPA or KEDA can both set the replica count. Set `replicas` to the scaler minimum.

## Tests

- Render cases: [`testdata/cases/`](testdata/cases/) (default, full, hpa, keda, hpa-and-keda)
- Chainsaw: [`e2e/`](e2e/) (custom command, KEDA ScaledObject, hpa skipped while keda is on)
