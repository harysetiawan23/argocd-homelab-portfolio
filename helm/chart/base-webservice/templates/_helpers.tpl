{{/*
Expand the name of the chart.
*/}}
{{- define "base-webservice.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
We truncate at 63 chars because some Kubernetes name fields are limited to this (by the DNS naming spec).
If release name contains chart name it will be used as a full name.
*/}}
{{- define "base-webservice.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "base-webservice.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "base-webservice.labels" -}}
helm.sh/chart: {{ include "base-webservice.chart" . }}
{{ include "base-webservice.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/*
Selector labels
*/}}
{{- define "base-webservice.selectorLabels" -}}
app.kubernetes.io/name: {{ include "base-webservice.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Guard: .Values.initContainers MUST be a map. The pre-change list shape is rejected
with a migration pointer so consumers can't silently break Image Updater wiring.
*/}}
{{- define "base-webservice.initContainersGuard" -}}
{{- if .Values.initContainers -}}
{{- if kindIs "slice" .Values.initContainers -}}
{{- fail "base-webservice: .Values.initContainers must be a map keyed by alias, not a list. See openspec/changes/image-updater-init-containers for the migration." -}}
{{- end -}}
{{- end -}}
{{- end }}

{{/*
Render the initContainers: block (key + list items) at column 0.
Call sites should pipe through `nindent N` to place under the correct parent.
Iterates keys in sortAlpha order for deterministic output.
*/}}
{{- define "base-webservice.renderInitContainers" -}}
{{- include "base-webservice.initContainersGuard" . -}}
{{- if .Values.initContainers }}
initContainers:
{{- range $key := keys .Values.initContainers | sortAlpha }}
{{- $init := index $.Values.initContainers $key }}
  - name: {{ $key }}
    image: "{{ $init.image.repository }}:{{ $init.image.tag }}"
    {{- with $init.image.pullPolicy }}
    imagePullPolicy: {{ . }}
    {{- end }}
    {{- with $init.command }}
    command: {{ . | toJson }}
    {{- end }}
    {{- with $init.args }}
    args: {{ . | toJson }}
    {{- end }}
    {{- with $init.env }}
    env:
      {{- toYaml . | nindent 6 }}
    {{- end }}
    {{- with $init.envFrom }}
    envFrom:
      {{- toYaml . | nindent 6 }}
    {{- end }}
    {{- with $init.volumeMounts }}
    volumeMounts:
      {{- toYaml . | nindent 6 }}
    {{- end }}
    {{- with $init.resources }}
    resources:
      {{- toYaml . | nindent 6 }}
    {{- end }}
    {{- with $init.securityContext }}
    securityContext:
      {{- toYaml . | nindent 6 }}
    {{- end }}
    {{- with $init.extraFields }}
    {{- toYaml . | nindent 4 }}
    {{- end }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Return the comma-prefixed image-list fragment for opted-in init containers.
Empty when no init is opted in. Output is "" or ",k1=repo1,k2=repo2".
Sorted by key for deterministic output.
*/}}
{{- define "base-webservice.imageUpdaterInitImageListFragment" -}}
{{- $out := "" -}}
{{- if .Values.initContainers -}}
{{- range $key := keys .Values.initContainers | sortAlpha -}}
{{- $init := index $.Values.initContainers $key -}}
{{- if and $init.imageUpdater $init.imageUpdater.enabled -}}
{{- $out = printf "%s,%s=%s" $out $key $init.image.repository -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- $out -}}
{{- end }}

{{/*
Render per-init Image Updater annotations (update-strategy, allow-tags, helm.image-name,
helm.image-tag) at column 0. Strategy/allowTags fall back to chart-level values when unset.
Call sites should pipe through `nindent N`.
*/}}
{{- define "base-webservice.imageUpdaterInitAnnotations" -}}
{{- if .Values.initContainers -}}
{{- $chartStrategy := default "latest" .Values.imageUpdater.strategy -}}
{{- $chartAllowTags := .Values.imageUpdater.allowTags -}}
{{- range $key := keys .Values.initContainers | sortAlpha }}
{{- $init := index $.Values.initContainers $key }}
{{- if and $init.imageUpdater $init.imageUpdater.enabled }}
{{- $strategy := default $chartStrategy $init.imageUpdater.strategy }}
{{- $allowTags := default $chartAllowTags $init.imageUpdater.allowTags }}
argocd-image-updater.argoproj.io/{{ $key }}.update-strategy: {{ $strategy }}
{{- if $allowTags }}
argocd-image-updater.argoproj.io/{{ $key }}.allow-tags: {{ $allowTags | quote }}
{{- end }}
argocd-image-updater.argoproj.io/{{ $key }}.helm.image-name: initContainers.{{ $key }}.image.repository
argocd-image-updater.argoproj.io/{{ $key }}.helm.image-tag: initContainers.{{ $key }}.image.tag
{{- end }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Render extra `images:` entries for the ImageUpdater CR — one per opted-in init.
Output starts at column 0 with `- alias: ...`. Caller pipes through `nindent N`.
*/}}
{{- define "base-webservice.imageUpdaterInitCREntries" -}}
{{- if .Values.initContainers -}}
{{- $chartStrategy := default "latest" .Values.imageUpdater.strategy -}}
{{- $chartAllowTags := .Values.imageUpdater.allowTags -}}
{{- range $key := keys .Values.initContainers | sortAlpha }}
{{- $init := index $.Values.initContainers $key }}
{{- if and $init.imageUpdater $init.imageUpdater.enabled }}
{{- $strategy := default $chartStrategy $init.imageUpdater.strategy }}
{{- $allowTags := default $chartAllowTags $init.imageUpdater.allowTags }}
- alias: {{ $key }}
  imageName: {{ $init.image.repository }}
  commonUpdateSettings:
    updateStrategy: {{ $strategy }}
    {{- if $allowTags }}
    allowTags: {{ $allowTags | quote }}
    {{- end }}
  manifestTargets:
    helm:
      name: initContainers.{{ $key }}.image.repository
      tag: initContainers.{{ $key }}.image.tag
{{- end }}
{{- end }}
{{- end }}
{{- end }}
