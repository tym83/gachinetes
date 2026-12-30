import { element, fileLab } from "./lab.js";

fileLab("bucks", `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: shop
spec:
  replicas: 6
  selector:
    matchLabels: { app: web }
  template:
    metadata:
      labels: { app: web }
    spec:
      containers:
        - name: web
          image: registry.example/shop/web:1.5
          resources:
            requests:
              cpu: "4"
              memory: 8Gi
`, (a) => [
  element("p", {}, `The namespace spends ${a.spent}.`),
  element("ul", {}, ...a.pods.map((p) => element("li", {}, p))),
  ...(a.refused ? [element("p", { class: "bad" }, a.refused)] : []),
]);
