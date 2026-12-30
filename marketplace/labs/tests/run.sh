#!/usr/bin/env bash
# Runs the lab tests in Playwright's own image, so that nothing but Docker is
# needed:
#
#   marketplace/labs/tests/run.sh [playwright test arguments...]
#
# SITE is the directory made by marketplace/labs/build.sh (_output/site by
# default) or the address of a running lab. STORE keeps pnpm's packages.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
IMAGE="${IMAGE:-mcr.microsoft.com/playwright:v1.49.1-noble}"
PNPM="${PNPM:-10.12.1}"
STORE="${STORE:-${root}/_output/pnpm-store}"
SITE="${SITE:-/repo/_output/site}"
SHOTS="${SHOTS:-${root}/_output/shots}"

mkdir -p "${STORE}" "${SHOTS}"
docker run --rm --init --ipc=host --user "$(id -u):$(id -g)" \
  -v "${root}:/repo" -v "${STORE}:/store" -v "${SHOTS}:/shots" -w /repo/marketplace/labs/tests \
  -e HOME=/tmp -e CI=true -e SITE="${SITE}" -e PNPM="${PNPM}" -e CAPTURES "${IMAGE}" \
  bash -c 'npx --yes "pnpm@${PNPM}" install --frozen-lockfile --store-dir /store --reporter=silent && exec node_modules/.bin/playwright test "$@"' run "$@"
