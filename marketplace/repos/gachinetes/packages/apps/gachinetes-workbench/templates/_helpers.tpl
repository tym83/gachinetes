{{- define "workbench.labels" -}}
app.kubernetes.io/name: gachinetes-workbench
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /* One part: a release of another component of this repository. Arguments: root, part, component, values. */ -}}
{{- define "workbench.release" -}}
---
apiVersion: helm.toolkit.fluxcd.io/v2
kind: HelmRelease
metadata:
  name: {{ .root.Release.Name }}-{{ .part }}
  labels: {{- include "workbench.labels" .root | nindent 4 }}
spec:
  # The names of a part's objects start with the name of the part.
  releaseName: {{ .root.Release.Name }}-{{ .part }}
  chartRef:
    kind: ExternalArtifact
    name: {{ printf "%s-%s" .root.Values.artifactPrefix .component | quote }}
    namespace: {{ .root.Values.artifactNamespace | quote }}
  interval: 5m
  timeout: 20m
  {{- if eq .part "cluster" }}
  # The nodes take minutes to install themselves.
  install: { disableWait: true }
  upgrade: { disableWait: true }
  {{- end }}
  values: {{- toYaml .values | nindent 4 }}
{{ end }}
