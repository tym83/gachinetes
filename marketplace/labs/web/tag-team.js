import { element, fileLab, table } from "./lab.js";

const pod = (name) => `apiVersion: v1
kind: Pod
metadata:
  name: ${name}
spec:
  containers:
    - name: train
      image: registry.example/train:3
      resources: { requests: { cpu: 2 } }
`;

const rows = (pods) => table(["Pod", "Status"], pods.map((p) => [p.name, p.status]));

fileLab("tag-team", ["red-1", "red-2", "red-3", "blue-1", "blue-2", "blue-3"].map(pod).join("---\n"), (a) => [
  element("h3", {}, "All six pods applied"),
  rows(a.before),
  ...(a.after ? [element("h3", {}, "The first job has finished"), rows(a.after)] : []),
], "ring");
