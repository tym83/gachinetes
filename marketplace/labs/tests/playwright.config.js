import { createServer } from "node:net";
import { defineConfig, devices } from "@playwright/test";

// SITE is a directory made by marketplace/labs/build.sh, or the address of
// a running handbook or lab. CHROMIUM is a browser to use instead of
// Playwright's own.
const site = process.env.SITE ?? "../../../_output/site";
// A free port, chosen once: the workers read this file again.
process.env.LAB_PORT ??= await new Promise((resolve) => {
  const probe = createServer().listen(0, "127.0.0.1", () => {
    const { port } = probe.address();
    probe.close(() => resolve(String(port)));
  });
});
const port = Number(process.env.LAB_PORT);
const remote = site.startsWith("http");

export default defineConfig({
  testDir: ".",
  timeout: 120_000,
  expect: { timeout: 30_000 },
  workers: 1,
  reporter: "list",
  use: { baseURL: remote ? site : `http://127.0.0.1:${port}`, locale: "en-GB",
    launchOptions: process.env.CHROMIUM ? { executablePath: process.env.CHROMIUM } : {} },
  webServer: remote ? undefined : { command: `node serve.js ${site} ${port}`, port },
  projects: [
    { name: "desktop", use: { ...devices["Desktop Chrome"] } },
    { name: "phone", use: { ...devices["Pixel 7"] } },
  ],
});
