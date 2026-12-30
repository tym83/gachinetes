import { element, fileLab, table } from "./lab.js";

fileLab("bout", `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: shop
spec:
  replicas: 2
  selector:
    matchLabels: { app: web }
  template:
    metadata:
      labels: { app: web }
    spec:
      containers:
        - name: web
          image: registry.example/shop/web:1.5
`, (a) => [
  element("p", {}, a.bouts.length ? `The referee calls a bout: ${a.bouts.join("; ")}` : "The referee calls no bout."),
  element("p", {}, `After a quarter of an hour the deployment has ${a.replicas} replicas of ${a.image || "no image"}.`),
  table(["Minute", "Who wrote", "What changed", "Replicas after"], a.rounds.map((r) => [r.minute, r.manager, r.changed, r.replicas])),
]);
