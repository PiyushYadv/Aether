{{- define "app.labels" -}}
app.kubernetes.io/name: app
app.kubernetes.io/instance: {{ .Release.Namespace }}
app.kubernetes.io/managed-by: aether
{{- end }}

{{- define "app.selector" -}}
app.kubernetes.io/name: app
app.kubernetes.io/instance: {{ .Release.Namespace }}
{{- end }}
