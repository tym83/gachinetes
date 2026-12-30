#!/usr/bin/env bash
# Takes gachi-scheduler for both architectures out of a Gachinetes release:
#
#   fetch.sh <version> <directory>
#
# The checksums are those the gachinetes chart records in files/releases.yaml.
set -euo pipefail

version="${1:?say which release, such as v0.2.0}"
out="${2:?say where the programs go}"
releases="$(cd "$(dirname "${BASH_SOURCE[0]}")/../repos/gachinetes/packages/apps/gachinetes/files" && pwd)/releases.yaml"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

for arch in amd64 arm64; do
  sum="$(python3 -c 'import sys, yaml; print(yaml.safe_load(open(sys.argv[1]))[sys.argv[2]][sys.argv[3]]["release"])' "${releases}" "${version}" "${arch}")"
  name="gachinetes_${version}_linux_${arch}"
  curl -fsSL --retry 5 -o "${tmp}/${name}.tar.gz" "https://github.com/tym83/gachinetes/releases/download/${version}/${name}.tar.gz"
  echo "${sum}  ${tmp}/${name}.tar.gz" | sha256sum --check --quiet
  mkdir -p "${out}/${arch}"
  tar -xzf "${tmp}/${name}.tar.gz" -C "${out}/${arch}" --strip-components=1 "${name}/gachi-scheduler"
done
