#!/usr/bin/env bash
# Pushes the charts that install without Cozystack as OCI charts:
#
#   push-charts.sh <tree made by stage.sh> <oci://registry/path> [helm push flags...]
#
# It prints one reference with a digest for each, for signing.
set -euo pipefail

tree="${1:?say which tree}"
target="${2:?say where to push}"
shift 2
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

for chart in apps/gachinetes apps/gachinetes-handbook apps/gachinetes-lab system/gachinetes-gym-cluster; do
  helm package "${tree}/packages/${chart}" --destination "${tmp}" >/dev/null
done
for package in "${tmp}"/*.tgz; do
  name="$(basename "${package}")"
  name="${name%-[0-9]*.tgz}"
  digest="$(helm push "${package}" "${target}" "$@" 2>&1 | sed -n 's/^Digest: //p')"
  [ -n "${digest}" ] || { echo "${package} was not pushed" >&2; exit 1; }
  echo "${target#oci://}/${name}@${digest}"
done
