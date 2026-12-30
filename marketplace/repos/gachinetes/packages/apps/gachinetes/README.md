# Gachinetes in Cozystack

This application creates a Gachinetes cluster in your tenant. Gachinetes is a build of Kubernetes, so it can't be added to a cluster that runs already. The application starts virtual machines with plain Ubuntu, and each of them installs the Gachinetes release and joins the others.

By default you get three control plane nodes and one worker. At its first boot every control plane node picks one of two builds of kube-apiserver at random and keeps it. `kyvctl mosaic` shows the result.

## Order a cluster

Choose Gachinetes in the catalog, or apply the resource:

```yaml
apiVersion: apps.cozystack.io/v1alpha1
kind: Gachinetes
metadata:
  name: demo
  namespace: tenant-example
spec:
  controlPlane:
    replicas: 3
  workers:
    replicas: 1
```

The nodes download the release from GitHub, check its SHA-256 checksum against the one recorded in the chart, and install it. In our sandbox a node took three to eight minutes. The first control plane node starts the cluster, and the others join one after another.

## Get in

The administrator's kubeconfig is in the Secret `gachinetes-<name>-admin-kubeconfig`, with the keys that Cozystack's own Kubernetes application uses:

| Key | Server |
|---|---|
| `admin.conf` | the address in `host`, or the Service if `host` is empty |
| `admin.svc` | the Service inside Cozystack |
| `super-admin.conf`, `super-admin.svc` | the same two, with the same user |

```bash
kubectl -n tenant-example get secret gachinetes-demo-admin-kubeconfig -o jsonpath='{.data.admin\.svc}' | base64 -d > gachinetes.kubeconfig
```

The API is reachable inside Cozystack only. To reach it from outside, set `external: true` for a LoadBalancer Service and `host` to the name or address you will use. Set `host` when you create the cluster, because it becomes part of the kube-apiservers' certificates.

If a node does not arrive, read its installation log. Put your public key in `sshKeys` when you create the cluster, then:

```bash
virtctl -n tenant-example ssh ubuntu@vmi/gachinetes-demo-worker-0 -c 'journalctl -u gachinetes-bootstrap'
```

A failed installation is tried again until it succeeds.

## Disks and restarts

**Without a `storageClass` a node loses its disk when its virtual machine restarts, and the data of etcd is on that disk.** A reboot from inside the node keeps the disk. A restart from the dashboard, an eviction, or a failed host does not.

A node that comes back with an empty disk installs itself again. It removes the etcd member and the Node of its predecessor and joins the cluster. This works while a majority of the control plane nodes is alive, two of three. If two of three restart together, or the only one does, everything stored in the cluster is gone.

For data you want to keep, set `storageClass` before you create the cluster. The nodes then get persistent disks.

## Sizes

A control plane node needs at least 2 vCPUs and 2 GiB of memory, a worker 1.5 GiB. Every node needs a disk of 15 GiB or more. The chart refuses smaller sizes. `memoryRequest` lets you ask the host for less memory than the machine may use, which helps on a busy host and may cost you the node when the host runs out.

Choose the number of control plane nodes when you create the cluster. Every node has a local load balancer with the addresses of the control plane nodes that existed when it was installed, and nodes added later are not in it.

## Upgrades

`version` decides which release a node installs at its first boot. Changing it does not touch nodes that are installed already. Upgrade those as described in [Operations](../../../../../../docs/OPERATIONS.md), node by node.

## Where the secrets are

Helm creates the certificate authorities, the join token, and the administrator's certificate at the first installation and reads them back at every upgrade. They are stored in Secrets of the tenant and nowhere else. Workers receive the token and the public certificate of the authority, and none of the private keys. The token does not expire, so that a node can rejoin at any time; whoever can read the Secret `gachinetes-<name>-worker` can add nodes to the cluster.

Removing the application removes the machines, their disks, and these Secrets.
