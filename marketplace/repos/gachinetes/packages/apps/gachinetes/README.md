# Gachinetes in Cozystack

This application creates a Gachinetes cluster in your tenant. The cluster runs on virtual machines with plain Ubuntu: one node for the control plane and as many workers as you ask for. Its store is kuberoot-store, which speaks etcd's API and keeps on tape every version that a compaction would drop. That is why the cluster can show any past state, bring back a deleted namespace, and play a change out on a copy of itself.

## Order a cluster

Choose Gachinetes in the catalog, or apply the resource:

```yaml
apiVersion: apps.cozystack.io/v1alpha1
kind: Gachinetes
metadata:
  name: demo
  namespace: tenant-example
spec:
  workers:
    replicas: 1
```

Every node downloads Kubernetes 1.37.2, the Gachinetes release, and kuberoot-store, checks their SHA-256 checksums against the ones recorded in this chart, and installs them. On our test machine both nodes were ready about two and a half minutes after they were switched on.

## Get in

The administrator's kubeconfig is in the Secret `gachinetes-<name>-admin-kubeconfig`, with the keys that Cozystack's own Kubernetes application uses:

| Key | Server |
|---|---|
| `admin.conf` | the address in `host`, or the Service if `host` is empty |
| `admin.svc` | the Service inside Cozystack |
| `super-admin.conf`, `super-admin.svc` | the same two, with the same user |

```bash
kubectl -n tenant-example get tenantsecret gachinetes-demo-admin-kubeconfig -o jsonpath='{.data.admin\.svc}' | base64 -d > gachinetes.kubeconfig
```

The API is reachable inside Cozystack only. To reach it from outside, set `external: true` for a LoadBalancer Service and `host` to the name or address you will use. Set `host` when you create the cluster, because it becomes part of the API server's certificate.

`gachictl` comes from the [release](https://github.com/tym83/gachinetes/releases) and works with this kubeconfig:

```bash
gachictl rewind -n shop --to 30m      # what changed in the last half hour
gachictl undelete ns/shop             # a deleted namespace, Secrets included
gachictl bouts                        # controllers that fight over a field
gachictl fantasy preview --pr 7 --manifests ./change \
  --image ghcr.io/tym83/gachinetes/gachi-fantasy-preview:v0.2.0
```

The API server compacts its store every minute here instead of every five, so the tape starts within the first minutes of the cluster.

## The VHS page

The node also serves the tape as a cassette in the browser, behind a password. The Service is `gachinetes-<name>-vhs`, the user is `gachi`, and the password is in the Secret of the same name. To open it from your computer, use [virtctl](https://kubevirt.io/user-guide/user_workloads/virtctl_client_tool/); `kubectl port-forward` does not reach the machine:

```bash
kubectl -n tenant-example get tenantsecret gachinetes-demo-vhs -o jsonpath='{.data.password}' | base64 -d
virtctl -n tenant-example port-forward vmi/gachinetes-demo-cp 8301:8301
```

Set `vhs.host` to publish the page through an Ingress. Whoever has the password can read the whole tape and undelete objects as an administrator.

## Restarts, and how to keep the tape

**Without a `storageClass` a node loses its disk when its virtual machine restarts.** A reboot from inside the node keeps the disk. A restart from the dashboard, an eviction, or a failed host does not. A worker that comes back with an empty disk installs itself again and rejoins. The control plane node has the store on its disk, and there is one such node.

There are two ways to keep the cluster:

- `storageClass` gives the nodes persistent disks. Set it before you create the cluster.
- `tape.replicaSecret` names a Secret of your tenant with an S3 bucket. The tape is shipped there all the time, encrypted for the [age](https://age-encryption.org) keys in `encryptionRecipient`. When the control plane node starts with an empty disk and finds a tape in the bucket, it restores the store from it before Kubernetes starts. The kubeconfig stays valid.

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: gachi-bucket
stringData:
  bucket: s3://my-bucket/gym
  s3Endpoint: https://s3.example.org
  s3Region: us-east-1
  s3AccessKey: "..."
  s3SecretKey: "..."
  encryptionRecipient: age1...
  ageIdentity: AGE-SECRET-KEY-1...
```

Without `ageIdentity` in the Secret the node can't open an encrypted tape by itself, and its installation stops with a message instead of starting an empty cluster over it.

## If a node does not arrive

Read its installation log:

```bash
kubectl -n tenant-example logs -l vm.kubevirt.io/name=gachinetes-demo-cp -c guest-console-log --tail=-1 | grep gachinetes-bootstrap
```

If the platform has turned the console log off, put your public key in `sshKeys` when you create the cluster, then:

```bash
virtctl -n tenant-example ssh ubuntu@vmi/gachinetes-demo-cp -c 'journalctl -u gachinetes-bootstrap'
```

A failed installation is tried again until it succeeds.

## Sizes

The control plane needs at least 2 vCPUs and 2 GiB of memory, a worker 1.5 GiB, and every node a disk of 15 GiB. The chart refuses smaller sizes. A fantasy runs on a worker as one pod with a limit of 4 GiB. `memoryRequest` lets you ask the host for less memory than the machine may use, which helps on a busy host and may cost you the node when the host runs out.

## What is different from the kuberoot distribution

The [distribution](../../../../../../distro/kuberoot/gachinetes) builds its own node image. Here the same programs run on Ubuntu with containerd, installed by kubeadm. Live migration of pods, `gachictl move`, needs CRI-O with a CRIU that Ubuntu 24.04 does not package, so it is not in this application.

`version` decides which release a node installs at its first boot. Changing it does not touch nodes that are installed already.

Helm creates the certificate authorities, the join token, the key that encrypts Secrets in the store, and the passwords at the first installation, and reads them back at every upgrade. They are in Secrets of the tenant. Workers receive the token and the public certificate of the authority, and none of the private keys. The token does not expire, so that a worker can rejoin at any time; whoever can read the Secret `gachinetes-<name>-worker` can add nodes to the cluster.

Removing the application removes the machines, their disks, and these Secrets. A tape in a bucket stays.
