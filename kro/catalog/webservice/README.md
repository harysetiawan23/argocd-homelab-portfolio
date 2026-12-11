# Webservice

An HTTP service deployed as an Argo Rollout with stable and canary Services. Everything else (HPA, routes, ingress, PDB, metrics, ConfigMap) is off until you enable it.

- Kind: `Webservice` (`kro.run/v1alpha1`)
- RGD: [`rgd.yaml`](rgd.yaml)
- Instance file: `application/webservice/<app>/instance.yaml` (namespace = folder name)

## Quick start

```yaml
apiVersion: kro.run/v1alpha1
kind: Webservice
metadata:
  name: example-api
spec:
  image:
    repository: ghcr.io/hary-devops/example-api
    tag: v1.0.0
  port: 8080
  imagePullSecrets:
    - name: ghcr-login
  routes:
    - name: private
      hostnames: [example-api.example.test]
    - name: public
      hostnames: [api.example.test]
      gateway: example-gateway-public
      sectionNames: [http, https]
      forwardedProto: https
  hpa:
    enabled: true
    maxReplicas: 3
```

## What it creates

| Resource | Name | Created when |
|---|---|---|
| Rollout (canary) | `<name>` | `rollout.strategy: canary` (default) |
| Rollout (blueGreen) | `<name>` | `rollout.strategy: blueGreen` |
| Service (stable / active) | `<name>` | always |
| Service (canary / preview) | `<name>-canary` | always |
| PersistentVolumeClaim | `<name>-<entry>` | one per `persistence` entry |
| HTTPRoute | `<name>-<entry.name>` | one per `routes` entry |
| Ingress | `<name>` | `ingress.enabled` |
| HorizontalPodAutoscaler | `<name>` | `hpa.enabled` |
| PodDisruptionBudget | `<name>` | `pdb.enabled` |
| PodMonitor | `<name>` | `metrics.enabled` and `metrics.podMonitor.enabled` |
| AnalysisTemplate | `<name>-success-rate` | `metrics.enabled` and `metrics.analysis.enabled` |
| ConfigMap | `<name>` | `configMap.enabled` |

`<name>` is `metadata.name`, or `fullnameOverride` when set. The pod selector label is always `app: <metadata.name>`.

Status: `stableService`, `canaryService`.

## Spec

```yaml
spec:
  image:
    repository: ghcr.io/org/app # required
    tag: v1.0.0 # required
    pullPolicy: IfNotPresent
  fullnameOverride: "" # object names; "" = metadata.name
  replicas: 1
  port: 80
  ports: [] # replaces `port`: [{name, containerPort, servicePort?, nodePort?, protocol?}]
  service:
    type: ClusterIP # ClusterIP | NodePort | LoadBalancer (canary Service stays ClusterIP)
    port: 0 # 0 = same as `port`
    nodePort: 0 # NodePort only; 0 = assigned
  resources: {}
  command: []
  args: []
  env: []
  envFrom: []
  imagePullSecrets: []
  podAnnotations: {}
  resourceAnnotations: {} # on the Rollout and Services
  initContainers: {} # named map, run in key order, see below
  persistence: [] # [{name, mountPath, size?, storageClass?, accessModes?, subPath?, annotations?}]
  volumes: []
  volumeMounts: []
  healthCheck:
    enabled: true # false removes both probes
    path: /healthz
    livenessPath: "" # override `path` for one probe
    readinessPath: ""
    initialDelaySeconds: 10
    periodSeconds: 15
    timeoutSeconds: 5
    failureThreshold: 3
  rollout:
    strategy: canary # canary | blueGreen
    steps: [{setWeight: 20}, {pause: {duration: 10s}}] # canary only
    maxSurge: 25%
    maxUnavailable: 25%
    autoPromotionEnabled: true # blueGreen only
    scaleDownDelaySeconds: 30 # blueGreen only
    revisionHistoryLimit: 3
  routes: [] # Gateway API HTTPRoutes, see below
  ingress:
    enabled: false
    className: ""
    annotations: {}
    hosts: [] # [{host, paths: [{path?, pathType?, portName?}]}]
    tls: []
  metrics:
    enabled: true # master switch for podMonitor and analysis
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
      envoyHttp: false # rollout-envoy-http ClusterAnalysisTemplate
  pdb:
    enabled: false
    minAvailable: 1
  hpa:
    enabled: false
    minReplicas: 1
    maxReplicas: 5
    targetCPUUtilization: 80
  configMap:
    enabled: false
    data: {}
```

### Init containers

`initContainers` is a named map. The key is the container name:

```yaml
initContainers:
  migrate:
    image:
      repository: ghcr.io/org/app-migrate
      tag: v1.0.0
    args: [migrate]
```

### Routes

Each `routes` entry becomes one HTTPRoute named `<name>-<entry.name>`, so one app can be on several gateways at once. Every rule sends traffic to the stable Service (weight 100) and the canary Service (weight 0).

```yaml
routes:
  - name: private # required, unique in the list
    hostnames: [example-api.example.test]
    gateway: example-gateway-private # default
    gatewayNamespace: example-gateway-system # default
    sectionNames: [http] # default; listeners, e.g. [http, https]
    forwardedProto: "" # default; "https" adds an X-Forwarded-Proto filter
    rules: [] # default: one catch-all rule
  - name: public
    hostnames: [api.example.test]
    gateway: example-gateway-public
    sectionNames: [http, https]
    forwardedProto: https
    rules:
      - matches:
          - path: { type: PathPrefix, value: /api }
        backendPort: 8081 # default: the first Service port
      - {} # everything else
```

Entries are not type-checked by the CRD (kro has no typed list of objects), so a typo in a field name is ignored rather than rejected. Check the rendered HTTPRoute with `kubectl get httproute -n <ns> -o yaml` after the first sync.

### Canary analysis

The AnalysisTemplate is created but not added to the steps. Reference it from `rollout.steps`:

```yaml
rollout:
  steps:
    - setWeight: 20
    - analysis:
        templates:
          - templateName: example-api-success-rate
    - setWeight: 100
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

- `replicas` is still written to the Rollout when `hpa.enabled` is true, so kro and the HPA can both set the replica count. Set `replicas` to the HPA minimum to keep them close.
- Init containers do not support raw `extraFields` (CEL cannot merge arbitrary maps), and there is no PreSync migration Job; use an init container.
- PVCs are deleted with the instance.

## Tests

- Render cases: [`testdata/cases/`](testdata/cases/)
- Chainsaw: [`e2e/`](e2e/) (default, canary, blueGreen, Helm parity, release features off)
