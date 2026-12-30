#!/usr/bin/env python3
"""Helm post-renderer for the sandbox: takes the site from ConfigMaps.

Before a release the image with the handbook and the labs is not in a
registry. sandbox-e2e.sh stores the site as a tar.gz cut into ConfigMaps, and
this puts it together in the pod, where the image would have it. The chart
itself is installed as it is. SITE_PARTS is the number of ConfigMaps.
"""
import os
import re
import sys
import pathlib

import yaml

containerfile = (pathlib.Path(__file__).resolve().parent.parent / "site/Containerfile").read_text(encoding="utf-8")
base = re.search(r"(?m)^FROM (\S+)$", containerfile).group(1)
parts = [f"gachinetes-site-{i:02}" for i in range(int(os.environ["SITE_PARTS"]))]

documents = [d for d in yaml.safe_load_all(sys.stdin) if d]
for document in documents:
    if document["kind"] != "Deployment":
        continue
    pod = document["spec"]["template"]["spec"]
    nginx = pod["containers"][0]
    nginx["image"] = base
    nginx["volumeMounts"].append({"name": "site", "mountPath": "/usr/share/nginx/html", "readOnly": True})
    pod["initContainers"] = [{
        "name": "site",
        "image": base,
        "command": ["sh", "-ec", "cat /parts/*/part | tar -xz -C /site; find /site -name '*.wasm' -exec gzip -9 -k {} +"],
        "resources": {"requests": {"cpu": "10m", "memory": "32Mi"}, "limits": {"cpu": "200m", "memory": "64Mi"}},
        "securityContext": nginx["securityContext"],
        "volumeMounts": [{"name": "site", "mountPath": "/site"}]
        + [{"name": p, "mountPath": f"/parts/{p}", "readOnly": True} for p in parts],
    }]
    pod["volumes"] += [{"name": "site", "emptyDir": {"sizeLimit": "128Mi"}}] + [{"name": p, "configMap": {"name": p}} for p in parts]
yaml.safe_dump_all(documents, sys.stdout, sort_keys=False)
