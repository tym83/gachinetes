#!/usr/bin/env bash
# Downloads cozypkg, Cozystack's package tool, into a directory:
#
#   cozypkg.sh <directory>
set -euo pipefail

VERSION=v1.8.1
declare -A SUMS=(
  [linux-amd64]=897233ef0c7d00122d01c0708548a3348c68ee85aed996a9705bd3b4fe5e1fc4
  [linux-arm64]=d5d080c9a3c868e9d7f61f8216d521bd330169bfb274971205cc7d66df5a17a5
)
mkdir -p "${1:?say where cozypkg goes}"
out="$(cd "$1" && pwd)"
arch="$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')"
file="${out}/cozypkg.tar.gz"
curl -fsSL -o "${file}" "https://github.com/cozystack/cozystack/releases/download/${VERSION}/cozypkg-linux-${arch}.tar.gz"
echo "${SUMS[linux-${arch}]}  ${file}" | sha256sum --check --quiet
tar -xzf "${file}" -C "${out}" cozypkg
echo "${out}/cozypkg"
