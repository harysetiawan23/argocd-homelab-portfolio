{{/*
Expand the name of the chart.
*/}}
{{- define "base-cronjob.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
*/}}
{{- define "base-cronjob.fullname" -}}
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
{{- define "base-cronjob.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "base-cronjob.labels" -}}
helm.sh/chart: {{ include "base-cronjob.chart" . }}
{{ include "base-cronjob.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/*
Selector labels
*/}}
{{- define "base-cronjob.selectorLabels" -}}
app.kubernetes.io/name: {{ include "base-cronjob.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Guard: .Values.initContainers MUST be a map. See base-webservice helpers for rationale.
*/}}
{{- define "base-cronjob.initContainersGuard" -}}
{{- if .Values.initContainers -}}
{{- if kindIs "slice" .Values.initContainers -}}
{{- fail "base-cronjob: .Values.initContainers must be a map keyed by alias, not a list. See openspec/changes/image-updater-init-containers for the migration." -}}
{{- end -}}
{{- end -}}
{{- end }}

{{- define "base-cronjob.renderInitContainers" -}}
{{- include "base-cronjob.initContainersGuard" . -}}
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

{{- define "base-cronjob.imageUpdaterInitImageListFragment" -}}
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

{{- define "base-cronjob.imageUpdaterInitAnnotations" -}}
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

{{- define "base-cronjob.imageUpdaterInitCREntries" -}}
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
