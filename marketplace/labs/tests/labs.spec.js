// Every lab is solved the way a learner would, and first answered wrongly:
// a check has to refuse a wrong answer and accept a right one.
import { expect, test } from "@playwright/test";

const LABS = ["rewind", "bout", "belt", "tag-team", "bucks", "aniki"];

test.beforeEach(async ({ page, baseURL }) => {
  page.on("pageerror", (e) => { throw e; });
  // Nothing may come from another host.
  await page.route((url) => url.origin !== new URL(baseURL).origin, (route) => { throw new Error(`the page asks ${route.request().url()}`); });
});

async function open(page, lab) {
  await page.goto(`/lab/${lab}.html`);
  await expect(page.locator("body")).toHaveAttribute("data-ready", "true");
}

async function check(page, verdict) {
  await page.getByRole("button", { name: "Check my work" }).click();
  await expect(page.locator("#verdict")).toHaveText(verdict);
}

const press = (page, name) => page.getByRole("button", { name, exact: true }).click();

async function run(page, command) {
  await page.locator("#command").fill(command);
  await page.locator("#command").press("Enter");
}

async function replace(page, ...changes) {
  const file = page.locator("#file");
  let text = await file.inputValue();
  for (const [from, to] of changes) {
    expect(text).toMatch(from);
    text = text.replace(from, to);
  }
  await file.fill(text);
}

test("rewind and undelete", async ({ page }) => {
  await open(page, "rewind");
  const out = page.locator("#out");
  await check(page, "The namespace shop is not back.");
  await run(page, "kubectl get pods -n shop");
  await expect(out).toContainText("No resources found in shop namespace.");
  await run(page, "gachictl undelete ns/shop --dry-run");
  await expect(out).toContainText("is restored and makes it again");
  await check(page, "The namespace shop is not back.");
  await run(page, "gachictl undelete ns/shop");
  await expect(out).toContainText("Not today: 5 back");
  await check(page, /payments address it had when it was deleted/);
  await run(page, "gachictl get cm/app -n shop --at 2027-01-11T09:10:00Z -o yaml");
  await expect(out).toContainText("https://pay.example/v2");
  await replace(page, [/payments: ""/, 'payments: "https://pay.example/v2"']);
  await run(page, "kubectl apply -f app.yaml");
  await check(page, "The configmap app lost its currency.");
  await replace(page, [/currency: ""/, "currency: USD"]);
  await run(page, "kubectl apply -f app.yaml");
  await check(page, "Done.");
  await press(page, "Start over");
  await check(page, "The namespace shop is not back.");
});

test("the bout", async ({ page }) => {
  await open(page, "bout");
  await press(page, "Play 15 minutes");
  await expect(page.locator("#result")).toContainText("spec.replicas");
  await check(page, /The bout goes on/);
  await replace(page, [/image: .*\n/, "\n"]);
  await check(page, /no longer delivers the image/);
  await press(page, "Start over");
  await replace(page, [/  replicas: 2\n/, ""]);
  await check(page, "Done.");
  await expect(page.locator("#result")).toContainText("The referee calls no bout.");
});

test("the belt", async ({ page }) => {
  await open(page, "belt");
  await check(page, /When the autoscaler scales web to 6, the write should be allowed/);
  await replace(page, [/argocd/, "hpa"]);
  await check(page, /alice with kubectl sets the image web:debug/);
  await replace(page, [/$/, `    - path: spec.template.spec.containers
      action: Warn
      holders:
        users: ["system:serviceaccount:ci:deployer"]
`]);
  await check(page, /another deployment/);
  await replace(page, [/namespaces: \[shop\]/, "names: [web]"]);
  await check(page, "Done.");
});

test("the tag team", async ({ page }) => {
  await open(page, "tag-team");
  await press(page, "Schedule");
  await check(page, "The red job runs whole, and 2 blue pods hold places without their third.");
  const team = (size) => ["red", "blue"].map((job) => [new RegExp(`  name: (${job}-\\d)\n`, "g"), `  name: $1\n  labels: { gym.gachinetes.dev/team: ${job} }\n  annotations: { gym.gachinetes.dev/team-size: "${size}" }\n`]);
  await replace(page, ...team(4));
  await check(page, /Nobody got in/);
  await press(page, "Start over");
  await replace(page, ...team(3));
  await check(page, "Done.");
  await expect(page.locator("#result")).toContainText("at the ropes");
});

test("three hundred bucks", async ({ page }) => {
  await open(page, "bucks");
  await press(page, "Create the pods");
  await expect(page.locator("#result")).toContainText("♂ three hundred bucks");
  await check(page, /The budget refuses a pod/);
  await replace(page, [/replicas: 6/, "replicas: 2"]);
  await check(page, "The shop needs at least 4 replicas.");
  await replace(page, [/replicas: 2/, "replicas: 4"], [/cpu: "4"/, 'cpu: "1"']);
  await check(page, /it asks for 1 CPUs/);
  await replace(page, [/cpu: "1"/, 'cpu: "2"']);
  await check(page, /The budget refuses a pod/);
  await replace(page, [/memory: 8Gi/, "memory: 4Gi"]);
  await check(page, "Done.");
});

test("Aniki's advice", async ({ page }) => {
  await open(page, "aniki");
  await press(page, "Ask Aniki");
  await expect(page.locator("#result tbody tr")).not.toHaveCount(0);
  await check(page, "Aniki still has something to say.");
  await replace(page, [/hostNetwork: true\n      containers/, `topologySpreadConstraints:
        - { maxSkew: 1, topologyKey: kubernetes.io/hostname, whenUnsatisfiable: ScheduleAnyway, labelSelector: { matchLabels: { app: web } } }
      containers`], [/replicas: 1/, "replicas: 2"], [/:latest/, ":1.5"], [/privileged: true/, "allowPrivilegeEscalation: false"],
  [/hostPath: .*/, "emptyDir: {}"]);
  await check(page, "Aniki still has something to say.");
  await expect(page.locator("#result tbody tr")).toHaveCount(2);
  await replace(page, [/          volumeMounts/, `          resources: { requests: { cpu: 100m } }
          readinessProbe: { httpGet: { path: /, port: 80 } }
          volumeMounts`]);
  await check(page, "Done.");
});

test("a broken file is answered with what is wrong with it", async ({ page }) => {
  for (const lab of LABS.slice(1)) {
    await open(page, lab);
    await page.locator("#file").fill("a: [");
    await check(page, /yaml|YAML/);
  }
});

test("the list links every lab, shows what is done, and fits the screen", async ({ page }) => {
  await open(page, "bucks");
  await replace(page, [/replicas: 6/, "replicas: 4"], [/cpu: "4"/, 'cpu: "2"'], [/memory: 8Gi/, "memory: 4Gi"]);
  await check(page, "Done.");
  await page.goto("/lab/");
  await expect(page.locator("#labs li", { hasText: "Three hundred bucks" })).toContainText("Done.");
  await expect(page.locator("#labs a")).toHaveCount(LABS.length);
  for (const path of ["/", "/handbook/", "/lab/", ...LABS.map((l) => `/lab/${l}.html`)]) {
    await page.goto(path);
    const [content, screen] = await page.evaluate(() => [document.documentElement.scrollWidth, document.documentElement.clientWidth]);
    expect(content, `${path} is wider than the screen`).toBeLessThanOrEqual(screen);
  }
});
