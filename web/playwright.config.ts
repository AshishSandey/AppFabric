import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./tests/api",
  timeout: 30_000,
  retries: 0,
  reporter: [["list"]],
  use: {
    baseURL: process.env.APPFABRIC_URL ?? "http://localhost:8080",
  },
});
