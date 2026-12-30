#!/usr/bin/env bash
# Builds the browser labs and the handbook into one directory of static files.
#
#   marketplace/labs/build.sh engine   # the two WASM modules
#   marketplace/labs/build.sh test     # the engines' own tests, natively
#   marketplace/labs/build.sh site     # pages, handbook and the modules into OUT
#   marketplace/labs/build.sh all      # everything
#
# gym.wasm is the packages of the main module, ring.wasm the scheduler's.
# OUT is where the site goes (default _output/site).
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
OUT="${OUT:-${root}/_output/site}"
WASM="${WASM:-${root}/_output/wasm}"

engine() {
  mkdir -p "${WASM}"
  local flags=(-trimpath -ldflags "-s -w")
  (cd "${root}" && GOOS=js GOARCH=wasm go build "${flags[@]}" -o "${WASM}/gym.wasm" ./marketplace/labs/gym)
  (cd "${root}/scheduler" && GOOS=js GOARCH=wasm go build "${flags[@]}" -o "${WASM}/ring.wasm" ./cmd/gachi-lab-ring)
  # The loader has to be the one of the Go that built the modules.
  install -m 0644 "$(cd "${root}" && go env GOROOT)/lib/wasm/wasm_exec.js" "${WASM}/wasm_exec.js"
  ls -l "${WASM}"
}

engine_test() {
  (cd "${root}" && go vet ./marketplace/labs/gym && go test ./marketplace/labs/gym)
  (cd "${root}/scheduler" && go vet ./cmd/gachi-lab-ring && go test ./cmd/gachi-lab-ring)
}

site() {
  [ -f "${WASM}/ring.wasm" ] || { echo "no modules in ${WASM}; run $0 engine first" >&2; exit 1; }
  (cd "${root}/marketplace/site" && go run . -root "${root}" -out "${OUT}")
  mkdir -p "${OUT}/lab"
  cp -R "${root}/marketplace/labs/web/." "${OUT}/lab/"
  cp "${WASM}/gym.wasm" "${WASM}/ring.wasm" "${WASM}/wasm_exec.js" "${OUT}/lab/"
}

case "${1:-all}" in
  engine) engine ;;
  test) engine_test ;;
  site) site ;;
  all) engine_test; engine; site ;;
  *) echo "usage: $0 [engine|test|site|all]" >&2; exit 2 ;;
esac
