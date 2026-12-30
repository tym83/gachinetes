// What the lab pages share: loading a WASM module, showing output, the check.
export const $ = (selector) => document.querySelector(selector);

// element("td", { class: "n" }, 5) makes an element; text is never read as HTML.
export function element(tag, attributes = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attributes)) if (v !== undefined) e.setAttribute(k, v);
  e.append(...children.filter((c) => c !== undefined && c !== null).map((c) => (c instanceof Node ? c : String(c))));
  return e;
}

export function table(head, rows) {
  const cell = (c) => element("td", typeof c === "number" ? { class: "n" } : {}, c);
  return element("div", { class: "wide", tabindex: "0" }, element("table", {},
    element("thead", {}, element("tr", {}, ...head.map((h) => element("th", { scope: "col" }, h)))),
    element("tbody", {}, ...rows.map((r) => element("tr", {}, ...r.map(cell))))));
}

// load runs a module and returns its function: a request goes in, the answer
// comes out, and an Error is thrown.
async function load(module) {
  await import("./wasm_exec.js");
  const go = new globalThis.Go();
  const ready = new Promise((resolve) => globalThis.addEventListener(`gachinetes-${module}-ready`, resolve, { once: true }));
  const response = await fetch(`${module}.wasm`);
  if (!response.ok) throw new Error(`${module}.wasm: ${response.status}`);
  const { instance } = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
  go.run(instance);
  await ready;
  const call = globalThis[module === "gym" ? "gachinetesGym" : "gachinetesRing"];
  return (request) => {
    const answer = call(JSON.stringify(request));
    if (answer instanceof Error) throw answer;
    return JSON.parse(answer);
  };
}

const passed = () => new Set(JSON.parse(localStorage.getItem("gachinetes-labs") ?? "[]"));
export const isPassed = (lab) => passed().has(lab);

// start opens a lab: it loads the module and hands it to setup, which returns
// the check: what is still missing, or "" when the lab is done.
export async function start(lab, setup, module = "gym") {
  const verdict = $("#verdict");
  try {
    const check = setup(await load(module));
    $("#check").addEventListener("click", () => {
      let missing;
      try { missing = check(); } catch (e) { missing = e.message; }
      verdict.className = missing ? "bad" : "good";
      verdict.textContent = missing || "Done.";
      if (!missing) localStorage.setItem("gachinetes-labs", JSON.stringify([...passed().add(lab)]));
    });
    for (const control of document.querySelectorAll("[data-wait]")) control.disabled = false;
    document.body.dataset.ready = "true";
    verdict.textContent = "";
  } catch (e) {
    verdict.className = "bad";
    verdict.textContent = `The lab did not start: ${e.message}`;
    throw e;
  }
}

// fileLab is a lab about one file: Try shows what the engine makes of it.
export function fileLab(lab, first, show, module) {
  start(lab, (ask) => {
    const file = $("#file");
    const result = $("#result");
    const request = () => ({ lab, file: file.value });
    const attempt = () => {
      try { result.replaceChildren(...show(ask(request()))); } catch (e) { result.replaceChildren(element("p", { class: "bad" }, e.message)); }
    };
    const reset = () => { file.value = first; result.replaceChildren(); };
    $("#try").addEventListener("click", attempt);
    $("#reset").addEventListener("click", reset);
    reset();
    return () => { attempt(); return ask(request()).missing; };
  }, module);
}
