{{/* vim: set filetype=mustache: */}}
{{/*
A commented {{ define "ghost" }} and {{ end }}.
*/}}
{{- define "chart.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "chart.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride }}
{{- else if .Values.name }}
{{- .Values.name }}
{{- else }}
{{- range $k, $v := .Values }}{{ if $v }}{{ break }}{{ end }}{{ end }}
{{- end }}
{{- end }}

{{ define "chart.labels" }}
{{- with .Values.labels }}
{{ toYaml . }}
{{- else with .Values.extra }}
{{ print "{{ end }}" `{{ end }}
{{ end }}` '}' "\"}}" }}
{{- /* {{ end }} */ -}}
{{- end -}}
{{ end }}
{{- block "chart.extra" . }}
{{- block "chart.inner" . }}{{ end }}
{{- end }}
