#!/usr/bin/env bash
# Installs the catalog's applications into a tenant namespace with helm, as
# Cozystack would, and checks that they work. Nothing cluster-scoped is made.
#
#   sandbox-e2e.sh site        handbook and labs, from _output/site
#   sandbox-e2e.sh cluster     a Gachinetes cluster, until its nodes are ready
#   sandbox-e2e.sh workbench   the workbench against the API server, dry run
#   sandbox-e2e.sh remove      everything this script installed
#
# Environment:
#   NAMESPACE        tenant namespace (required)
#   CONTEXT          kubeconfig context (required)
#   CLUSTER          release name of the cluster (default: gachinetes-demo)
#   CLUSTER_VALUES   values for the cluster  (default: the smallest that works)
set -euo pipefail

tools="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "${tools}/../.." && pwd)"
: "${NAMESPACE:?set NAMESPACE to a tenant namespace}" "${CONTEXT:?set CONTEXT}"
CLUSTER="${CLUSTER:-gachinetes-demo}"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

k() { kubectl --context "${CONTEXT}" -n "${NAMESPACE}" "$@"; }
h() { helm --kube-context "${CONTEXT}" -n "${NAMESPACE}" "$@"; }
say() { printf '\n==> %s\n' "$*"; }
charts() { "${tools}/stage.sh" "${work}/stage" >/dev/null; echo "${work}/stage/gachinetes/packages/apps"; }

site() {
  local apps app part parts=0
  apps="$(charts)"
  say "the site as ConfigMaps, in place of the image a release would bring"
  tar -C "${root}/_output/site" -czf "${work}/site.tar.gz" .
  mkdir "${work}/parts"
  split -b 700K -d "${work}/site.tar.gz" "${work}/parts/"
  for part in "${work}"/parts/*; do
    # Not apply: its annotation would hold the part a second time.
    k create configmap "gachinetes-site-$(basename "${part}")" --from-file="part=${part}" --dry-run=client -o yaml |
      k replace --force -f - >/dev/null
    parts=$((parts + 1))
  done
  for app in handbook lab; do
    say "gachinetes-${app}"
    SITE_PARTS="${parts}" h upgrade --install "gachinetes-${app}-demo" "${apps}/gachinetes-${app}" \
      --post-renderer "${tools}/site-from-configmaps.py" --wait --timeout 5m | grep STATUS
    k get deployment,service "gachinetes-${app}-demo"
  done
}

# wait_for runs a command until it succeeds.
wait_for() { # seconds command...
  local deadline=$((SECONDS + $1))
  shift
  until "$@"; do
    [ "${SECONDS}" -lt "${deadline}" ] || { echo "gave up waiting: $*" >&2; return 1; }
    sleep 10
  done
}

# inside runs kubectl against the new cluster from a pod of the tenant, with
# the kubeconfig the application left there.
inside() { k exec -i "${CLUSTER}-client" -- kubectl --kubeconfig /admin/admin.svc "$@"; }

nodes_ready() {
  local want ready
  want="$(k get vm -l "app.kubernetes.io/instance=${CLUSTER}" -o name | wc -l)"
  ready="$(inside get nodes --no-headers 2>/dev/null | awk '$2 == "Ready"' | wc -l || true)"
  [ "${want}" -gt 0 ] && [ "${ready}" -eq "${want}" ]
}

cluster() {
  local values="${CLUSTER_VALUES:-${tools}/sandbox-cluster.yaml}"
  say "${CLUSTER}"
  h upgrade --install "${CLUSTER}" "$(charts)/gachinetes" --values "${values}" | grep STATUS
  k run "${CLUSTER}-client" --image=docker.io/alpine/k8s:1.37.0 --restart=Never --dry-run=client -o json \
    --command -- sleep infinity |
    python3 -c '
import json, sys
pod = json.load(sys.stdin)
pod["spec"]["volumes"] = [{"name": "admin", "secret": {"secretName": sys.argv[1]}}]
c = pod["spec"]["containers"][0]
c["volumeMounts"] = [{"name": "admin", "mountPath": "/admin", "readOnly": True}]
c["securityContext"] = {"allowPrivilegeEscalation": False, "capabilities": {"drop": ["ALL"]}}
pod["spec"]["securityContext"] = {"runAsNonRoot": True, "runAsUser": 65534, "seccompProfile": {"type": "RuntimeDefault"}}
pod["spec"]["automountServiceAccountToken"] = False
c["env"] = [{"name": "HOME", "value": "/tmp"}]
c["resources"] = {"requests": {"cpu": "10m", "memory": "32Mi"}, "limits": {"cpu": "100m", "memory": "128Mi"}}
json.dump(pod, sys.stdout)' "${CLUSTER}-admin-kubeconfig" | k apply -f - >/dev/null
  k wait --for=condition=Ready "pod/${CLUSTER}-client" --timeout=5m
  say "waiting for the nodes"
  wait_for 1800 nodes_ready
  inside get nodes -o wide
  say "now run tests/acceptance.sh from a machine that reaches the cluster"
}

workbench() {
  say "the workbench: rendered, and accepted by the API server without being stored"
  h template gachinetes-workbench-demo "$(charts)/gachinetes-workbench" | k apply --dry-run=server -f -
}

remove() {
  local release
  k delete pod "${CLUSTER}-client" --ignore-not-found --wait=false
  for release in gachinetes-handbook-demo gachinetes-lab-demo "${CLUSTER}"; do
    h uninstall "${release}" --ignore-not-found --wait --timeout 10m
  done
  k get configmap -o name | grep '^configmap/gachinetes-site-[0-9]*$' | while read -r part; do k delete "${part}"; done
}

case "${1:-}" in
  site | cluster | workbench | remove) "$1" ;;
  *) sed -n '2,14s/^# \{0,1\}//p' "$0" >&2; exit 2 ;;
esac
