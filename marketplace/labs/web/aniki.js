import { element, fileLab, table } from "./lab.js";

fileLab("aniki", `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: shop
spec:
  replicas: 1
  selector:
    matchLabels: { app: web }
  template:
    metadata:
      labels: { app: web }
    spec:
      hostNetwork: true
      containers:
        - name: web
          image: registry.example/shop/web:latest
          securityContext:
            privileged: true
          volumeMounts:
            - { name: data, mountPath: /data }
      volumes:
        - name: data
          hostPath: { path: /srv/shop }
`, (a) => [
  a.findings.length
    ? table(["Field", "What Aniki says", "A warning at apply"], a.findings.map((f) => [f.path, f.advice, f.serious ? "yes" : "no"]))
    : element("p", {}, "Aniki has nothing to say."),
]);
