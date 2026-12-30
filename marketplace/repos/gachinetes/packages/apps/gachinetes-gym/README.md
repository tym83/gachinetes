# Gachinetes Gym

This application installs the referee and the scheduler of Gachinetes into a Kubernetes cluster you already have in the tenant. It does not touch the cluster's control plane.

Order it with the name of the cluster as the dashboard shows it:

```yaml
apiVersion: apps.cozystack.io/v1alpha1
kind: GachinetesGym
metadata:
  name: demo
  namespace: tenant-example
spec:
  cluster: my-cluster
```

Everything lands in the namespace `gachinetes` of that cluster, so a cluster takes one gym. The application reads the Secret `kubernetes-<cluster>-admin-kubeconfig` that Cozystack makes for its Kubernetes application.

## What you get

- **Bouts.** The referee watches the writes and calls a bout when two field managers keep taking a field from each other: `kubectl get bouts`. `referee.window` and `referee.switches` say how fast a fight has to be to count.
- **Belts.** A BeltPolicy names the field managers, users, or groups that may write a field. Other writes are refused or answered with a warning.
- **Budgets, contracts, training plans, protein shakes.** Their resources are described in the [overview](../../../../../../README.md).
- **Tag teams, weight classes, boys next door.** With `scheduler: true` gachi-scheduler runs beside the cluster's own scheduler and places the pods that set `schedulerName: gachi-scheduler`. The other pods stay with the cluster's scheduler.
- **Leather.** With `leather: true` pods in namespaces labelled `gym.gachinetes.dev/leather=on` are kept off the host.

The tape, `undelete`, and the fantasies need a store that keeps its history. They come with the [Gachinetes application](../gachinetes/README.md), which makes a cluster of its own.

gachi-scheduler is built from Kubernetes 1.37 and needs a cluster of version 1.34 or later. On an older cluster set `scheduler: false`; the rest works there.

Removing the application removes the referee, the scheduler, the policies, and the webhooks. The custom resource definitions, and the bouts, policies, and budgets in them, stay in the cluster.
