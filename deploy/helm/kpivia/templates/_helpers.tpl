{{- define "kpivia.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "kpivia.fullname" -}}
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

{{- define "kpivia.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ include "kpivia.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}

{{- define "kpivia.selectorLabels" -}}
app.kubernetes.io/name: {{ include "kpivia.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "kpivia.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "kpivia.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{- define "kpivia.image" -}}
{{- if .Values.image.digest -}}
{{ .Values.image.repository }}@{{ .Values.image.digest }}
{{- else -}}
{{ .Values.image.repository }}:{{ default .Chart.AppVersion .Values.image.tag }}
{{- end -}}
{{- end }}

{{/* Required secrets: fail at render time with a clear message. */}}
{{- define "kpivia.requireSecrets" -}}
{{- $_ := required "secrets.database.existingSecret is required (a Secret holding the PostgreSQL DSN)" .Values.secrets.database.existingSecret -}}
{{- $_ := required "secrets.encryptionKeys.existingSecret is required (a Secret holding the keyring from `kpivia keys generate`)" .Values.secrets.encryptionKeys.existingSecret -}}
{{- end }}

{{/* Environment shared by the web, worker and migrate containers. */}}
{{- define "kpivia.env" -}}
- name: KPIVIA_DATABASE_URL
  valueFrom:
    secretKeyRef:
      name: {{ .Values.secrets.database.existingSecret }}
      key: {{ .Values.secrets.database.key }}
- name: KPIVIA_LOG_LEVEL
  value: {{ .Values.config.logLevel | quote }}
- name: KPIVIA_LOG_FORMAT
  value: {{ .Values.config.logFormat | quote }}
{{- end }}

{{/* Environment of the long-running server pods. */}}
{{- define "kpivia.serverEnv" -}}
{{ include "kpivia.env" . }}
- name: KPIVIA_HTTP_ADDR
  value: ":8080"
- name: KPIVIA_ENCRYPTION_KEYS_FILE
  value: /run/secrets/kpivia/{{ .Values.secrets.encryptionKeys.key }}
{{- with .Values.config.publicUrl }}
- name: KPIVIA_PUBLIC_URL
  value: {{ . | quote }}
{{- end }}
{{- with .Values.config.trustedProxies }}
- name: KPIVIA_HTTP_TRUSTED_PROXIES
  value: {{ . | quote }}
{{- end }}
{{- with .Values.config.metricsPort }}
- name: KPIVIA_METRICS_ADDR
  value: {{ printf ":%v" . | quote }}
{{- end }}
{{- if .Values.data.enabled }}
- name: KPIVIA_DATA_DIR
  value: {{ .Values.data.dir | quote }}
{{- end }}
{{- range $k, $v := .Values.config.extraEnv }}
- name: {{ $k }}
  value: {{ $v | quote }}
{{- end }}
{{- end }}
