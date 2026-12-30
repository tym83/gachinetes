# The Cozystack catalog of Gachinetes

Cozystack is a platform for building clouds, and its tenants order applications from a catalog. This directory adds Gachinetes to it. To install, read [INSTALL.md](../INSTALL.md); this page is for working on the catalog.

| Path | What |
|---|---|
| `repos/gachinetes/packages` | What is published: the charts, the application definitions, and the list of both (`sources/gachinetes.yaml`) |
| `scheduler/` | The image of `gachi-scheduler`, with the program taken from the release |
| `labs/` | The browser labs. `gym/` and `scheduler/cmd/gachi-lab-ring` compile the project's own packages to WebAssembly |
| `site/` | Makes the handbook from the documents of this repository, and the image with both |
| `index/gachinetes.yaml` | The entry for the community index |
| `tests/acceptance.sh` | Checks an ordered cluster: rewind, undelete, a bout, a belt, a tag team, a fantasy, the VHS page |
| `tools/` | The commands below |

`make gen` writes the application definitions from each chart's `values.schema.json` and logo. `make check` renders the charts, compares what is written in two places, and breaks each of the checked rules on purpose to see the check fail. It needs Helm, PyYAML, and ShellCheck. `make validate` runs `cozypkg validate`; `tools/cozypkg.sh <directory>` downloads `cozypkg`. `make lab-test` builds the site into `_output/site` and solves every lab in a browser, wrongly first.

`tools/vm-stand` runs the machines of a rendered cluster chart with QEMU and without KubeVirt, for a computer with `/dev/kvm`. `tools/sandbox-e2e.sh` installs the charts into a tenant of a live Cozystack without connecting the repository.

## Release

1. Set the version in `index/gachinetes.yaml`, in the charts, in the site image that two of them name, and in `INSTALL.md`; `make check` compares them.
2. Merge, and push the tag: `git tag catalog-v0.1.0 && git push origin catalog-v0.1.0`.
3. Run `gh workflow run publish.yml --ref main -f version=v0.1.0`. It builds the images for amd64 and arm64, publishes them, the catalog, and the charts, and signs each of them.
4. After the first release, make the new packages public: `site`, `gachi-scheduler`, `catalog`, and the four under `charts/`.
