{{- /*
One node: a virtual machine that boots plain Ubuntu, takes the scripts and its
Secret from two small disks and installs the Gachinetes release itself.
Arguments: root, role (control-plane or worker), name, size.
*/ -}}
{{- define "gachinetes.node" -}}
{{- $v := .root.Values }}
{{- $cpu := .size.cpuLimit | default (toString .size.cores) }}
apiVersion: kubevirt.io/v1
kind: VirtualMachine
metadata:
  name: {{ .name }}
  labels:
    {{- include "gachinetes.labels" .root | nindent 4 }}
    cozystack.gachinetes.dev/role: {{ .role }}
spec:
  runStrategy: Always
  {{- if $v.storageClass }}
  dataVolumeTemplates:
    - metadata:
        name: {{ .name }}
      spec:
        source:
          registry:
            url: {{ printf "docker://%s" $v.nodeImage | quote }}
        storage:
          storageClassName: {{ $v.storageClass | quote }}
          resources:
            requests:
              storage: {{ $v.diskSize }}
  {{- end }}
  template:
    metadata:
      labels:
        app.kubernetes.io/name: gachinetes
        app.kubernetes.io/instance: {{ .root.Release.Name }}
        cozystack.gachinetes.dev/role: {{ .role }}
    spec:
      hostname: {{ .name }}
      subdomain: {{ .root.Release.Name }}-nodes
      evictionStrategy: None
      terminationGracePeriodSeconds: 60
      affinity:
        podAntiAffinity:
          preferredDuringSchedulingIgnoredDuringExecution:
            - weight: 100
              podAffinityTerm:
                topologyKey: kubernetes.io/hostname
                labelSelector:
                  matchLabels:
                    app.kubernetes.io/instance: {{ .root.Release.Name }}
                    cozystack.gachinetes.dev/role: {{ .role }}
      domain:
        cpu:
          cores: {{ .size.cores }}
        memory:
          guest: {{ .size.memory }}
        resources:
          requests:
            cpu: {{ mul 50 .size.cores }}m
            memory: {{ .size.memoryRequest | default .size.memory }}
          limits:
            cpu: {{ $cpu | quote }}
            memory: {{ .size.memory }}
        devices:
          disks:
            - { name: root, disk: { bus: virtio } }
            {{- if not $v.storageClass }}
            - { name: data, serial: gachidata, disk: { bus: virtio } }
            {{- end }}
            - { name: cloudinit, disk: { bus: virtio } }
            - { name: scripts, disk: { bus: virtio } }
            - { name: identity, disk: { bus: virtio } }
            {{- if and $v.tape.replicaSecret (eq .role "control-plane") }}
            - { name: replica, disk: { bus: virtio } }
            {{- end }}
          # The node's address has to be the pod's: the API server reaches the
          # tape and the referee by it, and the nodes each other.
          interfaces:
            - { name: default, bridge: {} }
      networks:
        - { name: default, pod: {} }
      {{- if eq .role "control-plane" }}
      readinessProbe:
        httpGet: { path: /readyz, port: 6443, scheme: HTTPS }
        initialDelaySeconds: 60
        periodSeconds: 10
        timeoutSeconds: 5
      {{- end }}
      volumes:
        {{- if $v.storageClass }}
        - name: root
          dataVolume: { name: {{ .name }} }
        {{- else }}
        - name: root
          containerDisk: { image: {{ $v.nodeImage | quote }} }
        - name: data
          emptyDisk: { capacity: {{ $v.diskSize }} }
        {{- end }}
        - name: scripts
          configMap: { name: {{ .root.Release.Name }}-scripts, volumeLabel: gachiscripts }
        - name: identity
          secret: { secretName: {{ .root.Release.Name }}-{{ .role }}, volumeLabel: gachiidentity }
        {{- if and $v.tape.replicaSecret (eq .role "control-plane") }}
        - name: replica
          secret: { secretName: {{ $v.tape.replicaSecret }}, volumeLabel: gachireplica }
        {{- end }}
        - name: cloudinit
          cloudInitNoCloud:
            secretRef: { name: {{ .root.Release.Name }}-cloud-init }
{{- end }}
