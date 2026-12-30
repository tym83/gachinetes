#!/usr/bin/env bash
# Builds cozypkg, Cozystack's package tool, into a directory:
#
#   cozypkg.sh <directory>
#
# The releases don't have the validate command yet, so it is built from a
# pinned commit.
set -euo pipefail

COZYSTACK_COMMIT="${COZYSTACK_COMMIT:-ff52aeb44e54d5e851ca18a343e7b66a15c9e571}"
mkdir -p "${1:?say where cozypkg goes}"
out="$(cd "$1" && pwd)"
source_dir="$(mktemp -d)"
trap 'rm -rf "${source_dir}"' EXIT

git clone --quiet --filter=blob:none --no-checkout https://github.com/cozystack/cozystack.git "${source_dir}"
git -C "${source_dir}" checkout --quiet "${COZYSTACK_COMMIT}"
(cd "${source_dir}" && go build -o "${out}/cozypkg" ./cmd/cozypkg)
"${out}/cozypkg" validate --help >/dev/null
echo "${out}/cozypkg"
