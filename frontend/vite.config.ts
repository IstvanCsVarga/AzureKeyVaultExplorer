import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  // The web view of macOS 13, the oldest that Strongroom runs on.
  build: { target: "safari16" },
  plugins: [react()],
  test: { environment: "jsdom", setupFiles: "src/test/setup.ts" },
});
