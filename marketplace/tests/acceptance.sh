#!/usr/bin/env bash
# What the Gachinetes application promises, checked on a cluster that was ordered.
#
#   KUBECONFIG=… tests/acceptance.sh
#
# It needs kubectl and gachictl in PATH, and makes and deletes namespaces whose
# names start with accept-. With VHS_URL and VHS_PASSWORD_FILE it checks the
# VHS page too. It prints a line for every check and fails if any failed.
set -uo pipefail
FANTASY_IMAGE=${FANTASY_IMAGE:-ghcr.io/tym83/gachinetes/gachi-fantasy-preview:v0.2.0}
tmp=$(mktemp -d); fails=0; started=$(date +%s)
trap 'command rm -rf -- "$tmp"' EXIT

check() { # check WHAT COMMAND…
  local what=$1; shift
  if "$@" >"$tmp/out" 2>&1; then echo "PASS $(($(date +%s) - started))s  $what"
  else echo "FAIL $(($(date +%s) - started))s  $what"; sed 's/^/      /' "$tmp/out" | tail -12; fails=$((fails + 1)); fi
}
waitfor() { local s=$1; shift; for _ in $(seq "$s"); do "$@" >/dev/null 2>&1 && return 0; sleep 1; done; "$@"; }
says() { local text=$1 out; shift; out=$("$@" 2>&1); printf '%s\n' "$out"; grep -q -- "$text" <<<"$out"; }
no() { ! "$@"; }
info() { kubectl get --raw /apis/tape.gachinetes.dev/v1/info; }
number() { info | grep -o "\"$1\":[0-9]*" | cut -d: -f2; }
compacted_past() { [ "$(number compacted)" -gt "$1" ]; }
namespace() { kubectl create namespace "$1" >/dev/null; waitfor 30 kubectl -n "$1" get serviceaccount default; }
placed() { kubectl -n accept-teams get pods -l "gym.gachinetes.dev/team=$1" -o jsonpath='{range .items[*]}{.spec.nodeName}{"\n"}{end}' | grep -c . ; }
placed_is() { [ "$(placed "$1")" -eq "$2" ]; }

echo "== the cluster"
check "every node is Ready" waitfor 300 bash -c 'n=$(kubectl get nodes --no-headers) && [ -n "$n" ] && ! grep -v " Ready " <<<"$n"'
check "the tape answers" waitfor 120 info

echo "== a namespace to lose"
namespace accept-shop
kubectl -n accept-shop create deployment web --image=registry.k8s.io/pause:3.10 --replicas=2 >/dev/null
kubectl -n accept-shop create configmap app --from-literal=greeting='boy next door' >/dev/null
kubectl -n accept-shop create secret generic db --from-literal=password=three-hundred-bucks >/dev/null
check "its pods run" kubectl -n accept-shop rollout status deployment/web --timeout=180s
start=$(number current)
check "the store compacts, and the tape keeps what it drops" waitfor 300 compacted_past "$start"
sleep 2; then_=$(date -u +%Y-%m-%dT%H:%M:%SZ); sleep 2
kubectl -n accept-shop patch configmap app --type merge -p '{"data":{"greeting":"deep dark fantasies"}}' >/dev/null
revision=$(kubectl -n accept-shop get configmap app -o jsonpath='{.metadata.resourceVersion}')
check "the change is compacted too" waitfor 180 compacted_past "$revision"
check "Kubernetes itself no longer has the old revision" says "too old\|compacted\|Expired" kubectl get --raw "/api/v1/namespaces/accept-shop/configmaps?resourceVersion=$start&resourceVersionMatch=Exact"
check "the tape has the old value" says "boy next door" gachictl get configmap/app -n accept-shop --at "$then_" -o yaml
check "rewind shows what changed since" says "changed.*ConfigMap.*app" gachictl rewind -n accept-shop --to "$then_"

echo "== undelete"
kubectl delete namespace accept-shop --wait=false >/dev/null
check "the namespace is gone" waitfor 120 no kubectl get namespace accept-shop
check "the graveyard has it" says Namespace gachictl graveyard -n accept-shop
check "undelete brings it back" gachictl undelete ns/accept-shop
check "the deployment runs again" kubectl -n accept-shop rollout status deployment/web --timeout=180s
check "the Secret has its password" bash -c '[ "$(kubectl -n accept-shop get secret db -o jsonpath="{.data.password}" | base64 -d)" = three-hundred-bucks ]'
check "the ConfigMap has its last value" says "deep dark fantasies" kubectl -n accept-shop get configmap app -o yaml

echo "== a bout and a belt"
namespace accept-gym
kubectl -n accept-gym create deployment war --image=registry.k8s.io/pause:3.10 >/dev/null
for i in 1 2 3 4 5 6; do
  if [ $((i % 2)) -eq 1 ]; then m=hpa r=3; else m=argocd r=2; fi
  kubectl -n accept-gym patch deployment war --field-manager=$m -p "{\"spec\":{\"replicas\":$r}}" >/dev/null; sleep 2
done
check "the referee calls the bout" waitfor 60 says "argocd ×3 vs hpa ×3" gachictl bouts
kubectl apply -f - >/dev/null <<'YAML'
apiVersion: gym.gachinetes.dev/v1
kind: BeltPolicy
metadata: { name: accept-replicas }
spec:
  match: { group: apps, kind: Deployment, namespaces: [accept-gym], names: [war] }
  belts: [{ path: spec.replicas, holders: { managers: [hpa] } }]
YAML
challenge() { says "belongs to manager hpa" kubectl -n accept-gym patch deployment war --field-manager=argocd -p "{\"spec\":{\"replicas\":$((RANDOM % 50 + 10))}}"; }
check "the belt refuses the challenger" waitfor 60 challenge
check "the holder writes" kubectl -n accept-gym patch deployment war --field-manager=hpa -p '{"spec":{"replicas":1}}'
kubectl delete beltpolicy accept-replicas >/dev/null

echo "== a tag team"
# The team asks for more than half of the workers each, and has one member more
# than there are workers, so it can never go in; with one member less it can.
workers=$(kubectl get nodes -l '!node-role.kubernetes.io/control-plane' -o name | wc -l)
cpu=$(kubectl get nodes -l '!node-role.kubernetes.io/control-plane' -o jsonpath='{.items[0].status.allocatable.cpu}')
team() { # team NAME SIZE CPU: SIZE members
  for i in $(seq "$2"); do kubectl apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: $1-$i
  namespace: accept-teams
  labels: { gym.gachinetes.dev/team: $1 }
  annotations: { gym.gachinetes.dev/team-size: "$2" }
spec:
  containers: [{ name: c, image: registry.k8s.io/pause:3.10, resources: { requests: { cpu: $3 } } }]
YAML
  done
}
namespace accept-teams
half=$(awk -v c="$cpu" 'BEGIN { if (c ~ /m$/) { sub(/m$/, "", c) } else { c *= 1000 }; printf "%dm", c * 0.55 }')
team big $((workers + 1)) "$half"
sleep 25
check "a team with no room for its last member stays out" placed_is big 0
kubectl -n accept-teams get events --field-selector reason=FailedScheduling -o custom-columns=POD:.involvedObject.name,MESSAGE:.message --no-headers | sort -u | head -4 | sed 's/^/      /'
kubectl -n accept-teams delete pods -l gym.gachinetes.dev/team=big --wait >/dev/null
team duo 2 100m
check "a team that fits goes in together" waitfor 60 placed_is duo 2

echo "== a fantasy"
mkdir "$tmp/change"; cat >"$tmp/change/big.yaml" <<'YAML'
apiVersion: apps/v1
kind: Deployment
metadata: { name: big, namespace: accept-shop }
spec:
  replicas: 3
  selector: { matchLabels: { app: big } }
  template:
    metadata: { labels: { app: big } }
    spec:
      containers: [{ name: c, image: registry.k8s.io/pause:3.10, resources: { requests: { cpu: "3" } } }]
YAML
timeout 900 gachictl fantasy preview --pr 1 --manifests "$tmp/change" --image "$FANTASY_IMAGE" >"$tmp/fantasy" 2>"$tmp/fantasy.log"
check "the fantasy reports" test $? -eq 0
gachictl fantasy discard --pr 1 >/dev/null 2>&1
sed 's/^/      /' "$tmp/fantasy" "$tmp/fantasy.log" | head -40
check "the deployment would be made" grep -q "+ Deployment accept-shop/big" "$tmp/fantasy"
check "a pod would find no place" grep -q "! Pod accept-shop/big-" "$tmp/fantasy"
check "the cluster has not changed" no kubectl -n accept-shop get deployment big

if [ -n "${VHS_URL:-}" ]; then
  echo "== the VHS page"
  code() { curl -sk -o "$tmp/page" -w '%{http_code}' "$@" "$VHS_URL"; }
  check "without the password it is closed" bash -c "[ $(code) = 401 ]"
  check "with the password it opens" bash -c "[ $(code -u "gachi:$(cat "$VHS_PASSWORD_FILE")") = 200 ]"
fi

kubectl delete namespace accept-shop accept-gym accept-teams --wait=false >/dev/null
echo; if [ "$fails" -eq 0 ]; then echo "ALL PASSED in $(($(date +%s) - started))s"; else echo "$fails FAILED"; exit 1; fi
