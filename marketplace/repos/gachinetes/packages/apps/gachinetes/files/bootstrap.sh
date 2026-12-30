#!/usr/bin/env bash
# Turns a plain Ubuntu virtual machine into a node of a Gachinetes cluster.
# Runs as a systemd service until it succeeds, and does nothing on later boots.
#
# The control plane node runs what the distribution runs (profile.py in
# distro/kuberoot/gachinetes): kuberoot-store with its tape in place of etcd,
# gachi-scheduler in place of kube-scheduler, and gachi-tape and gachi-referee
# as services of the node. Workers are ordinary nodes.
#
# Two disks come with the machine: "gachiscripts" with this script and
# node.env, and "gachiidentity" with the Secret of the node's role. The control
# plane may have a third one, "gachireplica", with the bucket of the tape.
set -euo pipefail

scripts="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=/dev/null
source "${scripts}/node.env"
node="$(hostname)"
state=/var/lib/gachinetes-bootstrap
identity=/run/gachiidentity
replica=/run/gachireplica
work=/var/lib/gachinetes-release
store=/var/lib/kuberoot-store
pki=/etc/kubernetes/pki
export KUBECONFIG=/etc/kubernetes/super-admin.conf

say() { echo "gachinetes-bootstrap: $*"; }
die() { say "$*" >&2; exit 1; }

# prepare_disk moves what grows (images, the store, pods, the binaries) from
# the small root disk of a containerDisk to the machine's data disk. Machines
# with a persistent root disk have no data disk.
prepare_disk() {
  local disk=/dev/disk/by-id/virtio-gachidata dir
  [ -e "${disk}" ] || return 0
  if ! blkid "${disk}" >/dev/null; then
    say "formatting the data disk"
    mkfs.ext4 -q -L gachidata "${disk}"
  fi
  mkdir -p /data
  grep -q ' /data ' /etc/fstab || echo 'LABEL=gachidata /data ext4 defaults,nofail 0 2' >> /etc/fstab
  mountpoint -q /data || mount /data
  for dir in /var/lib/containerd "${store}" /var/lib/kubelet /var/log/pods /usr/local/bin "${work}"; do
    mkdir -p "/data${dir}" "${dir}"
    grep -q " ${dir} " /etc/fstab || echo "/data${dir} ${dir} none bind,nofail,x-systemd.requires-mounts-for=/data 0 0" >> /etc/fstab
    mountpoint -q "${dir}" || mount "${dir}"
  done
}

# fetch downloads a file unless it is there already, and refuses one whose
# checksum is not the one the chart records.
fetch() { # url sha256 file curl-arguments...
  local url="$1" sum="$2" file="$3"
  shift 3
  if echo "${sum}  ${file}" | sha256sum --check --quiet >/dev/null 2>&1; then return 0; fi
  say "downloading ${url}"
  # A connection that has stopped carrying data is given up and tried again.
  curl -fsSL --retry 5 --retry-all-errors --connect-timeout 30 --speed-limit 1024 --speed-time 60 -o "${file}.part" "$@" "${url}"
  echo "${sum}  ${file}.part" | sha256sum --check --quiet || die "${url} is not the file the chart was made for"
  mv "${file}.part" "${file}"
}

install_packages() {
  printf 'overlay\nbr_netfilter\n' > /etc/modules-load.d/gachinetes.conf
  modprobe -a overlay br_netfilter
  printf 'net.ipv4.ip_forward = 1\nnet.bridge.bridge-nf-call-iptables = 1\n' > /etc/sysctl.d/99-gachinetes.conf
  sysctl --quiet --system >/dev/null
  export DEBIAN_FRONTEND=noninteractive
  apt-get -o DPkg::Lock::Timeout=300 update -qq
  apt-get -o DPkg::Lock::Timeout=300 install -y -qq containerd conntrack socat ethtool >/dev/null
  mkdir -p /etc/containerd
  containerd config default | sed 's/SystemdCgroup = false/SystemdCgroup = true/' > /etc/containerd/config.toml
  grep -q 'SystemdCgroup = true' /etc/containerd/config.toml || die "containerd's configuration has no SystemdCgroup"
  systemctl enable --quiet containerd
  systemctl restart containerd
}

install_kubernetes() {
  local name sum
  mkdir -p /opt/cni/bin /etc/systemd/system/kubelet.service.d
  fetch "https://github.com/containernetworking/plugins/releases/download/${CNI}/cni-plugins-linux-${arch}-${CNI}.tgz" \
    "$(checksum cni)" "${work}/cni.tgz"
  tar -xzf "${work}/cni.tgz" -C /opt/cni/bin
  for name in kubelet kubeadm kubectl; do
    sum="$(checksum "${name}")"
    fetch "https://dl.k8s.io/release/${KUBERNETES}/bin/linux/${arch}/${name}" "${sum}" "${work}/${name}"
    install -m 0755 "${work}/${name}" "/usr/local/bin/${name}"
  done
  cat > /etc/systemd/system/kubelet.service <<'UNIT'
[Unit]
Description=kubelet
Wants=network-online.target
After=network-online.target containerd.service
StartLimitIntervalSec=0
[Service]
ExecStart=/usr/local/bin/kubelet
Restart=always
RestartSec=10
[Install]
WantedBy=multi-user.target
UNIT
  # The drop-in kubeadm expects, from its own package.
  cat > /etc/systemd/system/kubelet.service.d/10-kubeadm.conf <<'UNIT'
[Service]
Environment="KUBELET_KUBECONFIG_ARGS=--bootstrap-kubeconfig=/etc/kubernetes/bootstrap-kubelet.conf --kubeconfig=/etc/kubernetes/kubelet.conf"
Environment="KUBELET_CONFIG_ARGS=--config=/var/lib/kubelet/config.yaml"
EnvironmentFile=-/var/lib/kubelet/kubeadm-flags.env
ExecStart=
ExecStart=/usr/local/bin/kubelet $KUBELET_KUBECONFIG_ARGS $KUBELET_CONFIG_ARGS $KUBELET_KUBEADM_ARGS
UNIT
  systemctl daemon-reload
  systemctl enable --quiet kubelet
}

# install_gachinetes puts the release's programs and kuberoot-store in place.
install_gachinetes() {
  local name token sum
  fetch "https://github.com/tym83/gachinetes/releases/download/${RELEASE}/gachinetes_${RELEASE}_linux_${arch}.tar.gz" \
    "$(checksum release)" "${work}/release.tar.gz"
  tar -xzf "${work}/release.tar.gz" -C "${work}" --strip-components=1
  for name in gachi-tape gachi-referee gachi-scheduler gachictl; do
    install -m 0755 "${work}/${name}" "/usr/local/bin/${name}"
  done
  sum="$(checksum store)"
  # Anybody may read the image, but the registry wants a token all the same.
  token="$(curl -fsSL --retry 5 --retry-all-errors "https://ghcr.io/token?scope=repository:${STORE_REPOSITORY}:pull" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')"
  fetch "https://ghcr.io/v2/${STORE_REPOSITORY}/blobs/sha256:${sum}" "${sum}" "${work}/store.tar.gz" -H "Authorization: Bearer ${token}"
  tar -xzf "${work}/store.tar.gz" -C "${work}" --strip-components=3 usr/local/bin/kuberoot-store
  install -m 0755 "${work}/kuberoot-store" /usr/local/bin/kuberoot-store
}

checksum() { # name
  local variable
  variable="SHA256_$1_${arch}"
  [ -n "${!variable:-}" ] || die "the chart has no checksum of $1 for ${arch}"
  echo "${!variable}"
}

own_address() { ip -4 route get 1.1.1.1 | sed -n 's/.* src \([0-9.]*\).*/\1/p'; }

ready() { [ "$(curl -s --max-time 3 --cacert "${identity}/ca.crt" "https://${API_NAME}:6443/readyz" || true)" = ok ]; }

# service writes and starts a service of the node, as kuberoot would run it.
service() { # name description command...
  local name="$1" description="$2"
  shift 2
  cat > "/etc/systemd/system/${name}.service" <<UNIT
[Unit]
Description=${description}
Wants=network-online.target
After=network-online.target
RequiresMountsFor=${store}
StartLimitIntervalSec=0
[Service]
ExecStart=$*
Environment=HOME=/root
Restart=always
RestartSec=3
[Install]
WantedBy=multi-user.target
UNIT
  systemctl daemon-reload
  systemctl enable --quiet "${name}"
  systemctl restart "${name}"
}

replica_value() { cat "${replica}/$1" 2>/dev/null || true; }

# restore_store brings the store back from the bucket when this machine has
# lost its disk. A bucket that is there and cannot be read stops the
# installation: a new empty cluster would ship its tape over the old one.
restore_store() {
  local out identity_file=()
  mountpoint -q "${replica}" || return 0
  [ ! -s "${replica}/ageIdentity" ] || identity_file=(--age-identity "${replica}/ageIdentity")
  say "looking for the tape in $(replica_value bucket)"
  if out="$(AWS_ACCESS_KEY_ID="$(replica_value s3AccessKey)" AWS_SECRET_ACCESS_KEY="$(replica_value s3SecretKey)" \
    gachictl tape restore --from "$(replica_value bucket)" --s3-endpoint "$(replica_value s3Endpoint)" \
    --s3-region "$(replica_value s3Region | grep . || echo us-east-1)" "${identity_file[@]}" \
    --kuberoot-store /usr/local/bin/kuberoot-store --name gym --data-dir "${store}/member" 2>&1)"; then
    say "the store is back from the bucket: ${out}"
  elif grep -q 'the bucket holds no base of the tape' <<< "${out}"; then
    say "the bucket is empty: starting a new store"
  else
    rm -rf "${store}/member"
    die "the tape in the bucket could not be restored: ${out}"
  fi
}

start_store() {
  if [ ! -e "${state}/store" ]; then
    rm -rf "${store}/member"
    restore_store
    touch "${state}/store"
  fi
  service kuberoot-store "kuberoot-store: etcd's API, with the history on tape" /usr/local/bin/kuberoot-store \
    --name=gym "--data-dir=${store}/member" --keep-history "--history-retention=${TAPE_RETENTION}" \
    --listen-client-urls=http://127.0.0.1:2379 --listen-peer-urls=http://127.0.0.1:2380 --listen-tape-urls=http://127.0.0.1:2382
  for _ in $(seq 60); do
    ! curl -fs --max-time 3 http://127.0.0.1:2382/tape/v1/info >/dev/null || return 0
    sleep 2
  done
  die "kuberoot-store does not answer"
}

# place_keys puts the cluster's certificate authorities where kubeadm looks for
# them. The control plane issues its own certificates from them.
place_keys() {
  local file
  install -d -m 0700 "${pki}"
  for file in ca front-proxy-ca; do
    install -m 0644 "${identity}/${file}.crt" "${pki}/${file}.crt"
    install -m 0600 "${identity}/${file}.key" "${pki}/${file}.key"
  done
  install -m 0600 "${identity}/sa.key" "${pki}/sa.key"
  openssl rsa -in "${pki}/sa.key" -pubout -out "${pki}/sa.pub" 2>/dev/null
  install -m 0600 "${identity}/encryption.yaml" "${pki}/encryption.yaml"
}

write_config() { # template
  local sans name
  sans="\"${own}\", \"127.0.0.1\"" # port-forward
  for name in ${API_NAMES}; do sans="${sans}, \"${name}\""; done
  (
    umask 077
    sed -e "s/@TOKEN@/$(cat "${identity}/token")/" -e "s/@ADDRESS@/${own}/" -e "s/@KUBERNETES@/${KUBERNETES}/" \
      -e "s/@API_NAME@/${API_NAME}/" -e "s/@SANS@/${sans}/" "$1" > /run/kubeadm.yaml
  )
}

start_cluster() {
  # The Service leads here only when the API server is ready, and kubeadm
  # needs the name before that.
  grep -q " ${API_NAME}\$" /etc/hosts || echo "${own} ${API_NAME}" >> /etc/hosts
  start_store
  place_keys
  write_config "${scripts}/kubeadm.yaml"
  # kubeadm asks etcd for its version over HTTP, and kuberoot-store speaks
  # only gRPC there.
  kubeadm init --config /run/kubeadm.yaml --skip-token-print --ignore-preflight-errors=ExternalEtcdVersion
}

join_cluster() {
  local hash
  say "waiting for the control plane"
  until ready; do sleep 10; done
  hash="$(openssl x509 -pubkey -noout -in "${identity}/ca.crt" | openssl pkey -pubin -outform der | sha256sum | cut -d' ' -f1)"
  kubeadm join "${API_NAME}:6443" --token "$(cat "${identity}/token")" --discovery-token-ca-cert-hash "sha256:${hash}" \
    --cri-socket unix:///run/containerd/containerd.sock
}

# start_gym runs the distribution's own services, and applies what they need
# in the cluster.
start_gym() {
  local file
  for file in "${scripts}"/*-*.yaml "${scripts}/flannel.yaml"; do
    kubectl apply --server-side --force-conflicts --field-manager=gachinetes -f "${file}" >/dev/null
  done
  kubectl create clusterrolebinding gachinetes-admin --clusterrole cluster-admin --user gachinetes-admin \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl wait --for condition=Established crd --all --timeout=2m >/dev/null
  # kubeadm knows only kube-scheduler. The kubelet stops it when its manifest
  # goes, and gachi-scheduler takes its port and its credentials.
  rm -f /etc/kubernetes/manifests/kube-scheduler.yaml
  service gachi-scheduler "gachi-scheduler: kube-scheduler with the rules of the gym" /usr/local/bin/gachi-scheduler \
    --gym-kubeconfig=/etc/kubernetes/scheduler.conf --gym-leader-elect=false \
    --authentication-kubeconfig=/etc/kubernetes/scheduler.conf --authorization-kubeconfig=/etc/kubernetes/scheduler.conf
  service gachi-tape "gachi-tape: the history as the API tape.gachinetes.dev" /usr/local/bin/gachi-tape \
    --kubeconfig=/etc/kubernetes/admin.conf --store=http://127.0.0.1:2382 "--listen=${own}:9282" "--register=${own}" \
    "--encryption-config=${pki}/encryption.yaml"
  service gachi-referee "gachi-referee: bouts, belts and the rest of the gym's rules" /usr/local/bin/gachi-referee \
    --kubeconfig=/etc/kubernetes/admin.conf "--listen=${own}:9444" "--webhook-url=https://${own}:9444/belts"
  ship_tape
}

# ship_tape gives gachi-tape the bucket, without the key that opens the tape:
# the cluster only ever writes there.
ship_tape() {
  local file arguments=()
  mountpoint -q "${replica}" || return 0
  for file in "${replica}"/*; do
    [ "$(basename "${file}")" = ageIdentity ] || arguments+=("--from-file=${file}")
  done
  kubectl -n gachinetes create secret generic gachi-tape-replica "${arguments[@]}" --dry-run=client -o yaml |
    kubectl apply --server-side --force-conflicts --field-manager=gachinetes -f - >/dev/null
}

# start_vhs serves the project's page. "gachictl vhs" answers only on the
# loopback and with an administrator's rights, so nginx stands in front of it
# and asks for the password.
start_vhs() {
  apt-get -o DPkg::Lock::Timeout=300 install -y -qq nginx-light >/dev/null
  (
    umask 027
    printf 'gachi:%s\n' "$(openssl passwd -apr1 -in "${identity}/vhs-password")" > /etc/nginx/gachi-vhs.htpasswd
    chgrp www-data /etc/nginx/gachi-vhs.htpasswd
  )
  install -m 0644 "${scripts}/vhs.nginx" /etc/nginx/sites-available/gachi-vhs
  ln -sf ../sites-available/gachi-vhs /etc/nginx/sites-enabled/gachi-vhs
  rm -f /etc/nginx/sites-enabled/default
  service gachi-vhs "gachictl vhs: the tape as a cassette" /usr/local/bin/gachictl vhs --no-open --port=8300 \
    --kubeconfig=/etc/kubernetes/admin.conf
  nginx -t -q
  systemctl enable --quiet nginx
  systemctl restart nginx
}

mount_disk() { # label directory
  [ -e "/dev/disk/by-label/$1" ] || return 0
  mkdir -p "$2"
  mountpoint -q "$2" || mount -o ro,mode=0400 -L "$1" "$2"
}

main() {
  if [ -e "${state}/done" ]; then
    say "${node} is already set up"
    exit 0
  fi
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    aarch64) arch=arm64 ;;
    *) die "there is no Gachinetes release for $(uname -m)" ;;
  esac
  mkdir -p "${state}"
  mount_disk gachiidentity "${identity}"
  mount_disk gachireplica "${replica}"
  prepare_disk
  own="$(own_address)"
  say "${node} is ${own}"
  install_packages
  install_kubernetes
  if [ ! -e "${state}/member" ]; then
    if [ -e /etc/kubernetes/kubelet.conf ] || [ -e /etc/kubernetes/manifests/kube-apiserver.yaml ]; then
      say "cleaning up after an attempt that did not finish"
      kubeadm reset --force --cri-socket unix:///run/containerd/containerd.sock >/dev/null
      rm -rf /etc/cni/net.d
    fi
    if [ -e "${identity}/ca.key" ]; then
      install_gachinetes
      start_cluster
      touch "${state}/control-plane"
    else
      join_cluster
    fi
    rm -f /run/kubeadm.yaml
    touch "${state}/member"
  fi
  if [ -e "${state}/control-plane" ]; then
    start_gym
    start_vhs
  fi
  rm -rf "${work:?}"/*
  umount "${identity}"
  ! mountpoint -q "${replica}" || umount "${replica}"
  touch "${state}/done"
  say "${node} is a node of the cluster"
}

# The tests source this file.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
