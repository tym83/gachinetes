import { $, element, start } from "./lab.js";

const file = `apiVersion: v1
kind: ConfigMap
metadata:
  name: app
  namespace: shop
data:
  currency: ""
  payments: ""
`;

start("rewind", (ask) => {
  const out = $("#out");
  const input = $("#command");
  const history = [];
  let at = 0;
  let missing;
  const reset = () => {
    $("#file").value = file;
    out.replaceChildren();
    missing = ask({ lab: "rewind", op: "reset" }).missing;
  };
  $("#terminal").addEventListener("submit", (e) => {
    e.preventDefault();
    const command = input.value.trim();
    if (!command) return;
    history.push(command);
    at = history.length;
    const r = ask({ lab: "rewind", op: "run", command, files: { "app.yaml": $("#file").value } });
    missing = r.missing;
    out.append(element("div", { class: "in" }, `$ ${command}`), element("div", r.failed ? { class: "err" } : {}, r.output.trimEnd()));
    out.scrollTop = out.scrollHeight;
    input.value = "";
  });
  input.addEventListener("keydown", (e) => {
    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
    e.preventDefault();
    at = Math.max(0, Math.min(history.length, at + (e.key === "ArrowUp" ? -1 : 1)));
    input.value = history[at] ?? "";
  });
  $("#reset").addEventListener("click", reset);
  reset();
  return () => missing;
});
