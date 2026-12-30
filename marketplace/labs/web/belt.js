import { fileLab, table } from "./lab.js";

fileLab("belt", `apiVersion: gym.gachinetes.dev/v1
kind: BeltPolicy
metadata:
  name: web
spec:
  match:
    group: apps
    kind: Deployment
    namespaces: [shop]
  belts:
    - path: spec.replicas
      holders:
        managers: [argocd]
`, (a) => [
  table(["Who", "What", "The write is", "What the referee says"], a.writes.map((w) => [w.who, w.what, w.verdict, w.message || (w.warnings ?? []).join(" ")])),
]);
