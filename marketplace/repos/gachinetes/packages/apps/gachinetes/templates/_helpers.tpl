{{- define "gachinetes.labels" -}}
app.kubernetes.io/name: gachinetes
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /* Name of the Service in front of the kube-apiservers, as other tenants' pods reach it. */ -}}
{{- define "gachinetes.apiName" -}}
{{ .Release.Name }}.{{ .Release.Namespace }}.svc
{{- end }}

{{- /* Mebibytes in a quantity such as 2Gi or 1536Mi; the schema allows only these two units. */ -}}
{{- define "gachinetes.mebibytes" -}}
{{- if hasSuffix "Gi" . -}}{{ mul 1024 (trimSuffix "Gi" . | int) }}{{- else -}}{{ trimSuffix "Mi" . | int }}{{- end -}}
{{- end }}

{{- /* Sizes kubeadm or the images would refuse are refused here, before a virtual machine starts. */ -}}
{{- define "gachinetes.checkSizes" -}}
{{- if lt (include "gachinetes.mebibytes" .Values.controlPlane.memory | int) 2048 }}
{{- fail (printf "controlPlane.memory is %s, and a control plane node needs at least 2Gi" .Values.controlPlane.memory) }}
{{- end }}
{{- if lt (include "gachinetes.mebibytes" .Values.workers.memory | int) 1536 }}
{{- fail (printf "workers.memory is %s, and a worker needs at least 1536Mi" .Values.workers.memory) }}
{{- end }}
{{- if lt (trimSuffix "Gi" .Values.diskSize | int) 15 }}
{{- fail (printf "diskSize is %s, and a node needs at least 15Gi" .Values.diskSize) }}
{{- end }}
{{- if gt (len .Release.Name) 48 }}
{{- fail (printf "the name %s is too long: node names are made from it, and 48 characters is the most that fits" .Release.Name) }}
{{- end }}
{{- end }}

{{- define "gachinetes.kubeconfig" -}}
apiVersion: v1
kind: Config
clusters:
  - name: {{ .name }}
    cluster:
      server: {{ .server | quote }}
      certificate-authority-data: {{ .ca | b64enc }}
users:
  - name: gachinetes-admin
    user:
      client-certificate-data: {{ .cert | b64enc }}
      client-key-data: {{ .key | b64enc }}
contexts:
  - name: {{ .name }}
    context:
      cluster: {{ .name }}
      user: gachinetes-admin
current-context: {{ .name }}
{{- end }}

{{- define "gachinetes.controlPlane" -}}
app.kubernetes.io/instance: {{ .Release.Name }}
cozystack.gachinetes.dev/role: control-plane
{{- end }}

{{- /* What kube-apiserver and gachi-tape read; the argument is the key, in base64. */ -}}
{{- define "gachinetes.encryption" -}}
apiVersion: apiserver.config.k8s.io/v1
kind: EncryptionConfiguration
resources:
  - resources: [secrets]
    providers:
      - secretbox:
          keys: [{ name: key1, secret: {{ . | quote }} }]
      - identity: {}
{{- end }}
