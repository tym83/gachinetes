#!/usr/bin/env bash
# Makes the tree that is published and installed: a copy of the repository
# whose handbook and lab use the image that belongs to it.
#
#   stage.sh <directory>
#
# SITE_IMAGE is that image, and SCHEDULER_IMAGE the one of the gym. A release
# passes them with their digests; without them the images in the charts stay.
set -euo pipefail

out="${1:?say where the copy goes}"
repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/../repos/gachinetes" && pwd)"

[ ! -e "${out}/gachinetes" ] || { echo "${out}/gachinetes exists already" >&2; exit 1; }
mkdir -p "${out}"
cp -RL "${repo}" "${out}/gachinetes"
if [ -n "${SITE_IMAGE:-}" ]; then
  python3 - "${out}/gachinetes" "${SITE_IMAGE}" <<'PY'
import pathlib
import re
import sys

root, image = pathlib.Path(sys.argv[1]), sys.argv[2]
for app in ("gachinetes-handbook", "gachinetes-lab"):
    chart = root / "packages/apps" / app
    for name, pattern in (("values.yaml", r"(?m)^(image: ).*$"), ("values.schema.json", r'("default": ")ghcr\.io/[^"]*')):
        text, n = re.subn(pattern, lambda m: m.group(1) + image, (chart / name).read_text(encoding="utf-8"))
        if n != 1:
            sys.exit(f"{chart / name}: found {n} images, expected one")
        (chart / name).write_text(text, encoding="utf-8")
PY
  # The catalog entries carry the schemas.
  python3 "$(dirname "${BASH_SOURCE[0]}")/gen-appdefs.py" "${out}/gachinetes/packages/system/gachinetes-rd" >/dev/null
fi
if [ -n "${SCHEDULER_IMAGE:-}" ]; then
  values="${out}/gachinetes/packages/system/gachinetes-gym-cluster/values.yaml"
  sed -i "s|^  scheduler: ghcr.io/.*|  scheduler: ${SCHEDULER_IMAGE}|" "${values}"
  grep -qxF "  scheduler: ${SCHEDULER_IMAGE}" "${values}"
fi
echo "${out}/gachinetes"
