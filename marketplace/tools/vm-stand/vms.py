#!/usr/bin/env python3
"""Runs the virtual machines of a rendered chart with QEMU, where there is no KubeVirt.

    vms.py up <rendered.yaml> <containerdisk.img> <directory>
    vms.py start <directory> <machine>      with the disks it has
    vms.py erase <directory> <machine>      with new, empty disks, as a new instance gets them
    vms.py stop <directory> <machine>

It reads the VirtualMachines the chart makes and gives each the vCPUs, memory
and disks written there: the image as the root disk, the emptyDisk with its
serial, and the ConfigMaps and Secrets as ISO images with their volume labels.
dnsmasq answers for the Services: a name of a Service leads to the first
machine its selector finds, ready or not. What this does not show is KubeVirt
itself: scheduling, limits, readiness and the network of the tenant.
"""
import base64
import json
import os
import pathlib
import signal
import subprocess
import sys
import tempfile
import time

import yaml

NETWORK = "10.77.0"


def run(*args: str) -> None:
    subprocess.run(args, check=True, stdout=subprocess.DEVNULL)


def mebibytes(quantity: str) -> int:
    return int(quantity[:-2]) * (1024 if quantity.endswith("Gi") else 1)


def contents(obj: dict) -> dict[str, bytes]:
    files = {k: base64.b64decode(v) for k, v in (obj.get("data") or {}).items()} if obj["kind"] == "Secret" else {
        k: v.encode() for k, v in (obj.get("data") or {}).items()}
    return files | {k: v.encode() for k, v in (obj.get("stringData") or {}).items()}


def iso(path: pathlib.Path, label: str, files: dict[str, bytes]) -> None:
    with tempfile.TemporaryDirectory() as tmp:
        for name, content in files.items():
            pathlib.Path(tmp, name).write_bytes(content)
        run("genisoimage", "-quiet", "-J", "-r", "-V", label, "-o", str(path), tmp)


def network(machines: list[dict], services: list[dict], namespace: str, directory: pathlib.Path) -> None:
    run("ip", "link", "add", "br0", "type", "bridge")
    run("ip", "addr", "add", f"{NETWORK}.1/24", "dev", "br0")
    run("ip", "link", "set", "br0", "up")
    pathlib.Path("/proc/sys/net/ipv4/ip_forward").write_text("1", encoding="ascii")
    run("iptables", "-t", "nat", "-A", "POSTROUTING", "-s", f"{NETWORK}.0/24", "!", "-d", f"{NETWORK}.0/24", "-j", "MASQUERADE")
    lines = ["interface=br0", "bind-interfaces", f"dhcp-range={NETWORK}.10,static", f"dhcp-option=option:router,{NETWORK}.1", "dhcp-option=option:mtu,1400"]
    for m in machines:
        lines.append(f"dhcp-host={m['mac']},{m['ip']},{m['name']}")
        lines.append(f"host-record={m['name']}.{m['subdomain']}.{namespace}.svc,{m['ip']}")
    for s in services:
        chosen = [m for m in machines if (s["spec"].get("selector") or {}).items() <= m["labels"].items()]
        if chosen and s["spec"].get("clusterIP") != "None":
            lines.append(f"host-record={s['metadata']['name']}.{namespace}.svc,{chosen[0]['ip']}")
    config = directory / "dnsmasq.conf"
    config.write_text("\n".join(lines) + "\n", encoding="ascii")
    run("dnsmasq", f"--conf-file={config}", f"--dhcp-leasefile={directory}/leases")


def make_disks(directory: pathlib.Path, machine: dict) -> None:
    for disk in machine["disks"]:
        path = directory / disk["file"]
        path.unlink(missing_ok=True)
        if disk.get("base"):
            run("qemu-img", "create", "-q", "-f", "qcow2", "-b", disk["base"], "-F", "qcow2", str(path))
        else:
            run("qemu-img", "create", "-q", "-f", "qcow2", str(path), disk["size"])


def start(directory: pathlib.Path, machine: dict) -> None:
    name, tap = machine["name"], f"tap{machine['index']}"
    if not pathlib.Path("/sys/class/net", tap).exists():
        run("ip", "tuntap", "add", tap, "mode", "tap")
        run("ip", "link", "set", tap, "master", "br0", "up")
    args = ["qemu-system-x86_64", "-name", name, "-machine", "q35,accel=kvm", "-cpu", "host", "-smp", str(machine["cores"]),
            "-m", str(machine["memory"]), "-display", "none", "-daemonize", "-pidfile", str(directory / f"{name}.pid"),
            "-serial", f"file:{directory}/{name}.console", "-device", "virtio-rng-pci",
            "-netdev", f"tap,id=n,ifname={tap},script=no,downscript=no", "-device", f"virtio-net-pci,netdev=n,mac={machine['mac']}"]
    for i, disk in enumerate(machine["disks"]):
        serial = f",serial={disk['serial']}" if disk.get("serial") else ""
        args += ["-drive", f"if=none,id=d{i},file={directory / disk['file']},format=qcow2,discard=unmap", "-device", f"virtio-blk-pci,drive=d{i}{serial}"]
    for i, image in enumerate(machine["images"]):
        args += ["-drive", f"if=none,id=i{i},file={directory / image},format=raw,readonly=on", "-device", f"virtio-blk-pci,drive=i{i}"]
    run(*args)
    print(f"{name} runs at {machine['ip']}")


def stop(directory: pathlib.Path, machine: dict) -> None:
    pid_file = directory / f"{machine['name']}.pid"
    if not pid_file.exists():
        return
    pid = int(pid_file.read_text(encoding="ascii"))
    os.kill(pid, signal.SIGKILL)
    # The tap is free once nobody holds its other end.
    while pathlib.Path("/sys/class/net", f"tap{machine['index']}", "operstate").read_text(encoding="ascii").strip() == "up":
        time.sleep(0.2)
    pid_file.unlink(missing_ok=True)


def describe(index: int, vm: dict, objects: dict, base: str, directory: pathlib.Path) -> dict:
    spec, name = vm["spec"]["template"]["spec"], vm["metadata"]["name"]
    volumes = {v["name"]: v for v in spec["volumes"]}
    m = {"name": name, "index": index, "ip": f"{NETWORK}.{10 + index}", "mac": f"52:54:00:77:00:{10 + index:02x}",
         "labels": vm["spec"]["template"]["metadata"]["labels"], "subdomain": spec["subdomain"],
         "cores": spec["domain"]["cpu"]["cores"], "memory": mebibytes(spec["domain"]["memory"]["guest"]), "disks": [], "images": []}
    for disk in spec["domain"]["devices"]["disks"]:
        volume, file = volumes[disk["name"]], f"{name}-{disk['name']}"
        if "containerDisk" in volume:
            m["disks"].append({"file": file + ".qcow2", "base": base})
        elif "emptyDisk" in volume:
            m["disks"].append({"file": file + ".qcow2", "size": volume["emptyDisk"]["capacity"][:-1], "serial": disk.get("serial")})
        elif "cloudInitNoCloud" in volume:
            user = contents(objects["Secret", volume["cloudInitNoCloud"]["secretRef"]["name"]])["userdata"]
            meta = f"instance-id: {name}\nlocal-hostname: {name}\n".encode()
            iso(directory / (file + ".iso"), "cidata", {"user-data": user, "meta-data": meta})
            m["images"].append(file + ".iso")
        else:
            kind, ref = ("ConfigMap", volume["configMap"]) if "configMap" in volume else ("Secret", volume["secret"])
            iso(directory / (file + ".iso"), ref["volumeLabel"], contents(objects[kind, ref.get("name") or ref.get("secretName")]))
            m["images"].append(file + ".iso")
    return m


def up(rendered: str, base: str, directory: pathlib.Path) -> None:
    documents = [d for d in yaml.safe_load_all(pathlib.Path(rendered).read_text(encoding="utf-8")) if d]
    objects = {(d["kind"], d["metadata"]["name"]): d for d in documents}
    vms = [d for d in documents if d["kind"] == "VirtualMachine"]
    namespace = next(d["metadata"]["namespace"] for d in documents if d["metadata"].get("namespace"))
    directory.mkdir(parents=True, exist_ok=True)
    machines = [describe(i, vm, objects, base, directory) for i, vm in enumerate(vms)]
    (directory / "machines.json").write_text(json.dumps(machines), encoding="utf-8")
    network(machines, [d for d in documents if d["kind"] == "Service"], namespace, directory)
    for m in machines:
        make_disks(directory, m)
        start(directory, m)


def main() -> None:
    if len(sys.argv) == 5 and sys.argv[1] == "up":
        up(sys.argv[2], sys.argv[3], pathlib.Path(sys.argv[4]))
        return
    if len(sys.argv) != 4 or sys.argv[1] not in ("start", "erase", "stop"):
        sys.exit(__doc__)
    directory = pathlib.Path(sys.argv[2])
    machine = next(m for m in json.loads((directory / "machines.json").read_text(encoding="utf-8")) if m["name"] == sys.argv[3])
    stop(directory, machine)
    if sys.argv[1] == "erase":
        make_disks(directory, machine)
    if sys.argv[1] != "stop":
        start(directory, machine)


if __name__ == "__main__":
    main()
