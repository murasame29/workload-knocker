{{/* Expand the chart name. */}}
{{- define "workload-knocker.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* Create a default fully qualified app name. */}}
{{- define "workload-knocker.fullname" -}}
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

{{/* Chart name and version for labels. */}}
{{- define "workload-knocker.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* Common labels. */}}
{{- define "workload-knocker.labels" -}}
helm.sh/chart: {{ include "workload-knocker.chart" . | quote }}
{{ include "workload-knocker.selectorLabels" . }}
app.kubernetes.io/managed-by: {{ .Release.Service | quote }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}

{{/* Selector labels. */}}
{{- define "workload-knocker.selectorLabels" -}}
app.kubernetes.io/name: {{ include "workload-knocker.name" . | quote }}
app.kubernetes.io/instance: {{ .Release.Name | quote }}
{{- end }}

{{/* ServiceAccount name. */}}
{{- define "workload-knocker.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "workload-knocker.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- required "serviceAccount.name is required when serviceAccount.create is false" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/* ConfigMap name. */}}
{{- define "workload-knocker.configMapName" -}}
{{- default (include "workload-knocker.fullname" .) .Values.config.existingConfigMap }}
{{- end }}

{{/* Authorization policy ConfigMap name. */}}
{{- define "workload-knocker.authzConfigMapName" -}}
{{- default (printf "%s-authz" (include "workload-knocker.fullname" .) | trunc 63 | trimSuffix "-") .Values.authz.existingConfigMap }}
{{- end }}

{{/* Container image reference. Digest takes priority; an empty tag uses appVersion. */}}
{{- define "workload-knocker.image" -}}
{{- if .Values.image.digest }}
{{- printf "%s@%s" .Values.image.repository .Values.image.digest }}
{{- else }}
{{- printf "%s:%s" .Values.image.repository (default .Chart.AppVersion .Values.image.tag) }}
{{- end }}
{{- end }}

{{/* Operation mode and API secret env entries. Fails on inconsistent mode settings. */}}
{{- define "workload-knocker.apiEnv" -}}
{{- $mode := .Values.mode -}}
{{- if not (has $mode (list "full" "scheduled-stop" "off")) -}}
{{- fail (printf "mode must be one of full, scheduled-stop, off (got %q)" (toString $mode)) -}}
{{- end -}}
{{- if and (eq $mode "scheduled-stop") (not .Values.nightlyStop.enabled) -}}
{{- fail "mode scheduled-stop requires nightlyStop.enabled=true" -}}
{{- end -}}
{{- if and (eq $mode "off") .Values.nightlyStop.enabled -}}
{{- fail "mode off cannot be combined with nightlyStop.enabled=true" -}}
{{- end -}}
{{- if and .Values.nightlyStop.enabled (not .Values.nightlyStop.tokenSecret.name) -}}
{{- fail "nightlyStop.tokenSecret.name is required when nightlyStop.enabled=true (the CronJob authenticates with its own token)" -}}
{{- end -}}
{{- if and .Values.nightlyStop.enabled (eq .Values.nightlyStop.tokenSecret.name .Values.api.tokenSecret.name) (eq .Values.nightlyStop.tokenSecret.key .Values.api.tokenSecret.key) -}}
{{- fail "nightlyStop.tokenSecret must not reference the same secret key as api.tokenSecret" -}}
{{- end -}}
- name: OPERATION_MODE
  value: {{ $mode | quote }}
{{- with .Values.api.tokenSecret.name }}
- name: API_TOKEN
  valueFrom:
    secretKeyRef:
      name: {{ . | quote }}
      key: {{ $.Values.api.tokenSecret.key | quote }}
{{- end }}
{{- if .Values.nightlyStop.enabled }}
- name: NIGHTLY_STOP_TOKEN
  valueFrom:
    secretKeyRef:
      name: {{ .Values.nightlyStop.tokenSecret.name | quote }}
      key: {{ .Values.nightlyStop.tokenSecret.key | quote }}
{{- end }}
{{- end }}

{{/* Nightly stop curl image reference. Digest takes priority. */}}
{{- define "workload-knocker.nightlyStopImage" -}}
{{- $i := .Values.nightlyStop.image -}}
{{- if $i.digest }}
{{- printf "%s@%s" $i.repository $i.digest }}
{{- else }}
{{- printf "%s:%s" $i.repository $i.tag }}
{{- end }}
{{- end }}
