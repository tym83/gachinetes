# Gachinetes Workbench

This application orders a Gachinetes cluster, the handbook, and the labs at once. Each part is a separate release, `gachinetes-workbench-<name>-cluster`, `-handbook`, and `-lab`, and each can be left out.

The administrator's kubeconfig is in the Secret `gachinetes-workbench-<name>-cluster-admin-kubeconfig`, and the password of the VHS page in `gachinetes-workbench-<name>-cluster-vhs`. Set `storageClass` or `replicaSecret` if the data of the cluster matters: without either, a restart of the control plane's virtual machine erases it. The other settings of the cluster keep the defaults of the Gachinetes application. To change them, order that application by itself.
