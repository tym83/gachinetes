# Installing Gachinetes

[What Gachinetes is](README.md)

## What you will get

| Application | What it gives you | Cozystack | Any Kubernetes | Your own computer |
|---|---|---|---|---|
| Gachinetes | A Kubernetes cluster of its own, on virtual machines, with the tape as its store: rewind, undelete, fantasies, and the VHS page | yes | with [KubeVirt](https://kubevirt.io) in the cluster, because it makes virtual machines | no: it needs KubeVirt |
| Gachinetes Gym | The referee, the scheduler, and the admission policies in a cluster you already have | yes, in a cluster made by Cozystack's Kubernetes application | yes, as the chart `gachinetes-gym-cluster` | with kind |
| Gachinetes Handbook | This documentation as a site | yes | yes | with kind |
| Gachinetes Lab | Exercises with the project's own code, in the browser | yes | yes | with kind |
| Gachinetes Workbench | A cluster, the handbook, and the labs, ordered as one | yes | no: it needs Flux and the catalog of Cozystack; install the parts | no |

What works in a cluster depends on its store:

| Part | A cluster you already have | A cluster made by Gachinetes | Why |
|---|---|---|---|
| Bouts, belts, budgets, contracts | yes | yes | The referee is an ordinary client of the API and an admission webhook |
| Tag teams, weight classes, boys next door | from Kubernetes 1.34 | yes | A second scheduler, for the pods that ask for it |
| Leather | yes | yes | It is a ValidatingAdmissionPolicy |
| Rewind, history, graveyard, undelete | no | yes | etcd forgets old versions when it compacts. The tape is a feature of kuberoot-store, and a cluster can't change its store from the inside |
| Fantasies | no | yes | A fantasy starts from a copy of the cluster, and that copy is taken from the tape |
| The VHS page | no | yes | It shows the tape |

## In Cozystack

### What you need

- Cozystack 1.7.1 or later, the first release whose `cozypkg` checks the signature of a repository.
- For connecting it, administrator access to the Cozystack cluster, and the command `flux`, which `cozypkg` calls. The [Flux documentation](https://fluxcd.io/flux/installation/#install-the-flux-cli) says how to install it. For ordering, the kubeconfig of a tenant or the role `super-admin` in it. The role `admin` covers only the applications that come with Cozystack.
- For a Gachinetes cluster with the default sizes, 4 CPU and 8 GiB of memory in the tenant's quota, a little more for KubeVirt itself, and 20 GiB on a host's disk for each of the two nodes. The smallest cluster the chart accepts takes a control plane with 2 vCPUs and 2 GiB and a worker with 1 vCPU and 1.5 GiB.
- Access to the internet from the virtual machines: they download Kubernetes and Gachinetes at their first start.
- For the gym, a cluster made by Cozystack's Kubernetes application in the same tenant.

### Get cozypkg

Linux, amd64 (for arm64 replace `amd64` in all names):

```bash
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-linux-amd64.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
sha256sum --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-linux-amd64.tar.gz cozypkg
sudo install cozypkg /usr/local/bin/
```

macOS, Apple silicon (for Intel replace `arm64` with `amd64`):

```bash
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-darwin-arm64.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
shasum -a 256 --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-darwin-arm64.tar.gz cozypkg
sudo install cozypkg /usr/local/bin/
```

### Administrator: connect the repository

```bash
cozypkg tap oci://ghcr.io/tym83/gachinetes/catalog:v0.1.0
```

This registers the repository and installs nothing. To put its applications into the catalog, create a `Package`:

```bash
kubectl apply -f - <<EOF
apiVersion: cozystack.io/v1alpha1
kind: Package
metadata:
  name: gachinetes.apps
spec:
  variant: default
EOF
```

`cozypkg add gachinetes.apps` creates the same `Package` and asks for the variant in the terminal. There is one, so press Enter:

```
PackageSource: gachinetes.apps
Available variants:
  1. default
Select variant [1]:
```

`cozypkg` 1.8.1 can also ask about packages of the platform itself that this catalog does not need, such as `cozystack.keycloak`, and Enter installs them. If you see such a question, press Ctrl-C: nothing is created before the last answer. The manifest of the `Package` asks nothing.

The applications are there when this lists five:

```bash
kubectl get applicationdefinitions | grep gachinetes
```

The API server of Cozystack then restarts to learn the new kinds, which takes up to three minutes. Until it is done, an order can fail with `no matches for kind`. Wait for it:

```bash
until kubectl api-resources --api-group=apps.cozystack.io 2>/dev/null | grep gachinetes; do sleep 5; done
kubectl -n cozy-system rollout status deployment/cozystack-api
```

### Tenant: order a cluster

In the dashboard, open **Kubernetes Distributions** in the catalog, choose **Gachinetes**, give it a name and press the button that creates it. All settings have defaults.

The same as a manifest, for a tenant called `example`:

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

Without a `storageClass`, a restart of a virtual machine erases its node. [Restarts, and how to keep the tape](marketplace/repos/gachinetes/packages/apps/gachinetes/README.md#restarts-and-how-to-keep-the-tape) says what to set before the first order if the cluster matters.

### Open the cluster

The machine of the control plane is ready when the cluster's API answers. That takes several minutes, most of them for downloads:

```bash
kubectl -n tenant-example wait pod -l vm.kubevirt.io/name=gachinetes-demo-cp --for=condition=Ready --timeout=15m
```

Then, from your computer, through the Cozystack cluster. This takes [virtctl](https://kubevirt.io/user-guide/user_workloads/virtctl_client_tool/): `kubectl port-forward` does not reach these virtual machines, because they have the address of their pod.

```bash
kubectl -n tenant-example get tenantsecret gachinetes-demo-admin-kubeconfig -o jsonpath='{.data.admin\.svc}' \
  | base64 -d | sed 's#server: .*#server: https://127.0.0.1:6443#' >gachinetes.conf
virtctl -n tenant-example port-forward vmi/gachinetes-demo-cp 6443:6443
```

Forwarding a port takes a role in the tenant, such as `super-admin`. The kubeconfig of the tenant itself does not allow it.

In another terminal, wait for the nodes:

```bash
kubectl --kubeconfig gachinetes.conf wait node --all --for=condition=Ready --timeout=15m
kubectl --kubeconfig gachinetes.conf get nodes
```

Pods of the same tenant use the key `admin.svc` of that Secret as it is. For an address of its own, set `external: true` and `host` when you order the cluster.

The VHS page, with the user `gachi`:

```bash
kubectl -n tenant-example get tenantsecret gachinetes-demo-vhs -o jsonpath='{.data.password}' | base64 -d
virtctl -n tenant-example port-forward vmi/gachinetes-demo-cp 8301:8301
```

It is then at http://127.0.0.1:8301.

### Delete something and bring it back

Get `gachictl` as [described below](#on-your-own-computer). Then:

```bash
export KUBECONFIG=gachinetes.conf
kubectl create namespace shop
kubectl -n shop create secret generic till --from-literal=pin=300
kubectl delete namespace shop
gachictl undelete ns/shop
kubectl -n shop get secret till
```

### Tenant: order the gym

For a cluster that Cozystack's Kubernetes application made under the name `my-cluster`:

```yaml
apiVersion: apps.cozystack.io/v1alpha1
kind: GachinetesGym
metadata:
  name: demo
  namespace: tenant-example
spec:
  cluster: my-cluster
```

If that cluster runs Kubernetes older than 1.34, add `scheduler: false`.

### Update and remove

To update, the administrator runs `cozypkg tap` with the new version. The nodes of a running cluster keep the Gachinetes release they were installed with.

A tenant removes an order in the dashboard, or with

```bash
kubectl -n tenant-example delete gachinetes.apps.cozystack.io demo
```

This removes the virtual machines with their disks, the tape on them, and the Secrets. A tape shipped to a bucket stays in the bucket. The administrator takes the applications out of the catalog with

```bash
cozypkg del gachinetes.apps
cozypkg untap gachinetes.apps
```

Remove the orders first: afterwards nothing manages them any more.

## On any Kubernetes

### The gym

You need Kubernetes 1.34 or later, Helm 3.8 or later, and administrator rights in the cluster.

```bash
helm install gachinetes-gym oci://ghcr.io/tym83/gachinetes/charts/gachinetes-gym-cluster --version 0.1.0 \
  --namespace gachinetes --create-namespace --wait --timeout 5m
```

On an older cluster, add `--set scheduler=false`. We ran that on 1.31.

Keep the namespace `gachinetes`: the names inside the manifests expect it.

Watch two controllers fight over a field, and give one of them the belt:

```bash
kubectl create namespace gym
kubectl -n gym create deployment war --image=registry.k8s.io/pause:3.10
for i in 1 2 3; do
  kubectl -n gym patch deployment war --field-manager=hpa -p '{"spec":{"replicas":3}}'; sleep 2
  kubectl -n gym patch deployment war --field-manager=argocd -p '{"spec":{"replicas":2}}'; sleep 2
done
kubectl get bouts
kubectl apply -f - <<EOF
apiVersion: gym.gachinetes.dev/v1
kind: BeltPolicy
metadata:
  name: war-replicas
spec:
  match: {group: apps, kind: Deployment, namespaces: [gym], names: [war]}
  belts:
    - path: spec.replicas
      holders: {managers: [hpa]}
EOF
sleep 5
kubectl -n gym patch deployment war --field-manager=argocd -p '{"spec":{"replicas":9}}'
```

The last command is refused, and the message names the holder of the field.

`helm uninstall gachinetes-gym --namespace gachinetes` removes the referee, the scheduler, the policies, and the webhooks. The custom resource definitions stay, with the bouts and belts in them.

### The handbook and the labs

```bash
helm install gachinetes-handbook oci://ghcr.io/tym83/gachinetes/charts/gachinetes-handbook --version 0.1.0 \
  --namespace gachinetes-docs --create-namespace --wait
helm install gachinetes-lab oci://ghcr.io/tym83/gachinetes/charts/gachinetes-lab --version 0.1.0 \
  --namespace gachinetes-docs --wait
kubectl -n gachinetes-docs port-forward service/gachinetes-lab 8080:80
```

The labs are then at http://127.0.0.1:8080/lab/. The handbook opens the same way from `service/gachinetes-handbook`, at `/handbook/`.

### A whole Gachinetes cluster

This needs KubeVirt in the cluster, and nodes that offer `/dev/kvm`. If you have no KubeVirt yet:

```bash
kubectl apply --server-side -f https://github.com/kubevirt/kubevirt/releases/download/v1.10.0/kubevirt-operator.yaml
kubectl apply --server-side -f https://github.com/kubevirt/kubevirt/releases/download/v1.10.0/kubevirt-cr.yaml
kubectl -n kubevirt wait kubevirt kubevirt --for=condition=Available --timeout=10m
```

On Kubernetes older than 1.35, also turn off the image volumes of this KubeVirt release, because those clusters don't offer them:

```bash
kubectl -n kubevirt patch kubevirt kubevirt --type merge \
  -p '{"spec":{"configuration":{"developerConfiguration":{"disabledFeatureGates":["ImageVolume"]}}}}'
```

Then order the cluster. These are the smallest sizes the chart accepts; leave out the last three settings for the defaults:

```bash
helm install gachinetes-demo oci://ghcr.io/tym83/gachinetes/charts/gachinetes --version 0.1.0 \
  --namespace gachinetes-demo --create-namespace \
  --set controlPlane.memory=2Gi --set workers.memory=1536Mi --set workers.cores=1
```

[Open the cluster](#open-the-cluster) as in Cozystack, with the namespace `gachinetes-demo` in place of `tenant-example`. The names of the Secrets and Services are the same. The [settings](marketplace/repos/gachinetes/packages/apps/gachinetes/README.md) described for Cozystack are the values of this chart.

In kind the machines don't reach other pods of the same node, so the worker doesn't join and `virtctl` gets no connection. When both machines are running, let the node answer for its pods:

```bash
docker exec gachinetes-control-plane sh -c \
  'for f in /proc/sys/net/ipv4/conf/veth*/proxy_arp; do echo 1 >"$f"; done'
```

`helm uninstall gachinetes-demo --namespace gachinetes-demo` removes the machines, the tape on them, and the Secrets.

## On your own computer

With [kind](https://kind.sigs.k8s.io) the commands for the gym, the handbook, and the labs work as they are:

```bash
kind create cluster --name gachinetes --image kindest/node:v1.34.11
```

`gachictl` for Linux, amd64 (for arm64 replace `amd64` in all names):

```bash
curl -fsSLO https://github.com/tym83/gachinetes/releases/download/v0.2.0/gachinetes_v0.2.0_linux_amd64.tar.gz
curl -fsSLO https://github.com/tym83/gachinetes/releases/download/v0.2.0/checksums.txt
sha256sum --check --ignore-missing checksums.txt
tar -xzf gachinetes_v0.2.0_linux_amd64.tar.gz --strip-components=1 gachinetes_v0.2.0_linux_amd64/gachictl
sudo install gachictl /usr/local/bin/
```

The release has no files for macOS. With [Go](https://go.dev/dl/) 1.26.11 or later, build it from the same release:

```bash
go install github.com/tym83/gachinetes/cmd/gachictl@v0.2.0
```

In a cluster without the tape, `gachictl bouts`, `belts`, `bill`, `why`, and `contract` work. `rewind`, `history`, `graveyard`, and `undelete` need the tape.

## When it does not work

**The Deployment or the virtual machine has no pod.** The quota of the namespace is too small. The reason is in the events:

```bash
kubectl -n tenant-example get events --field-selector type=Warning
```

Order smaller nodes, free some of the quota, or ask the administrator for more.

**The nodes don't arrive.** Read the installation log of the control plane, and then of the worker, `gachinetes-demo-worker-0`:

```bash
kubectl -n tenant-example logs -l vm.kubevirt.io/name=gachinetes-demo-cp -c guest-console-log --tail=-1 | grep gachinetes-bootstrap
```

If the platform has turned the console log off, there is no such container. Then use [virtctl](https://kubevirt.io/user-guide/user_workloads/virtctl_client_tool/), with your public key in `sshKeys` from the time you ordered the cluster:

```bash
virtctl -n tenant-example ssh ubuntu@vmi/gachinetes-demo-cp -c 'journalctl -u gachinetes-bootstrap'
```

A failed installation is tried again until it succeeds. The machines download from `archive.ubuntu.com`, `dl.k8s.io`, `github.com`, and `ghcr.io`; the log names the address that didn't answer.

**`metadata.annotations: Too long` while installing KubeVirt.** Its resource definition is too large for a plain `kubectl apply`. Use `--server-side`, as above.

**A virtual machine stays `Scheduled`, with `failed to find disk file from ImageVolume` in its events.** KubeVirt uses a feature that the cluster has turned off. Turn it off in KubeVirt too, as above, and delete the instances; they are created again:

```bash
kubectl -n gachinetes-demo delete vmi --all
```

**`gachi-scheduler needs Kubernetes v1.34 or later`.** Helm stops with this message on an older cluster. Set `scheduler=false`.

**A pod of a tag team stays `Pending`.** The team goes in only when all of it fits. The events show whether members are missing or the nodes have no room:

```bash
kubectl -n gym get events --field-selector reason=FailedScheduling
```

**`the tape (tape.gachinetes.dev): the server is currently unable to handle the request`.** Right after the cluster starts or comes back from a bucket, the tape's own API needs a minute or two.

**`the tape (tape.gachinetes.dev): the server could not find the requested resource`.** This cluster has no tape. Only a cluster made by the Gachinetes application has one.

**`undelete` finds nothing.** The object was deleted before the tape began or after its retention ended. This shows the range:

```bash
gachictl tape
```
