{{- define "inspectai.image" -}}
image: "{{ .repository }}:{{ .tag }}"
imagePullPolicy: {{ .pullPolicy }}
{{- end }}

{{- define "inspectai.labels" -}}
app.kubernetes.io/part-of: inspectai
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
{{- end }}

{{/* Restarts the pods that read the ConfigMap when it changes. */}}
{{- define "inspectai.configChecksum" -}}
checksum/config: {{ include (print $.Template.BasePath "/config.yaml") . | sha256sum }}
{{- end }}

{{- define "inspectai.timescaleEnv" -}}
- name: TIMESCALE_PASSWORD
  valueFrom: {secretKeyRef: {name: {{ .Values.timescaledb.existingSecret }}, key: password}}
- {name: TIMESCALE_URL, value: "postgresql://postgres:$(TIMESCALE_PASSWORD)@timescaledb:5432/inspect"}
{{- end }}
