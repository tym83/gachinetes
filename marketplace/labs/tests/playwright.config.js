import { defineConfig, devices } from "@playwright/test";

// SITE is a directory made by marketplace/labs/build.sh, or the address of
// a running handbook or lab.
const site = process.env.SITE ?? "../../../_output/site";
const remote = site.startsWith("http");

export default defineConfig({
  testDir: ".",
  timeout: 120_000,
  expect: { timeout: 30_000 },
  workers: 1,
  reporter: "list",
  use: { baseURL: remote ? site : "http://127.0.0.1:8931", locale: "en-GB" },
  webServer: remote ? undefined : { command: `node serve.js ${site} 8931`, port: 8931 },
  projects: [
    { name: "desktop", use: { ...devices["Desktop Chrome"] } },
    { name: "phone", use: { ...devices["Pixel 7"] } },
  ],
});
