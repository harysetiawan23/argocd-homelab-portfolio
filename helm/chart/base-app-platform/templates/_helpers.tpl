{{/*
Full name — release name used as-is (matches the AppPlatform CR name).
*/}}
{{- define "base-app-platform.fullname" -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels.
*/}}
{{- define "base-app-platform.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ include "base-app-platform.fullname" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/*
Build the envFrom list: user-supplied entries + credential secret refs for
each enabled optional component. Injected into the AppPlatform CR spec.envFrom.
*/}}
{{- define "base-app-platform.envFrom" -}}
{{- $list := .Values.envFrom | default list -}}
{{- if .Values.redis.enabled -}}
{{- $list = append $list (dict "secretRef" (dict "name" (printf "%s-redis-credentials" (include "base-app-platform.fullname" .)))) -}}
{{- end -}}
{{- if .Values.queue.enabled -}}
{{- $list = append $list (dict "secretRef" (dict "name" (printf "%s-queue-credentials" (include "base-app-platform.fullname" .)))) -}}
{{- end -}}
{{- if .Values.database.enabled -}}
{{- $list = append $list (dict "secretRef" (dict "name" (printf "%s-db-credentials" (include "base-app-platform.fullname" .)))) -}}
{{- end -}}
{{- toYaml $list -}}
{{- end }}

