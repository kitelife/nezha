import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "哪吒-小能手",
  slug: "nezha",
  identifier: "ai.maxwell.nezha",
  version: "1.0.0",
  devUrl: "http://127.0.0.1:1420",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
  // The icon is build-time input and tray.png is embedded in Go; the SVGs
  // are design sources. None of them need to ship inside the app bundle.
  resourcesExclude: ["icon.png", "*.svg"],
});
