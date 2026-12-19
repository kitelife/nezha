import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "哪吒",
  slug: "nezha",
  identifier: "ai.maxwell.nezha",
  version: "1.2.0",
  devUrl: "http://127.0.0.1:1420",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
  // The icon is build-time input and tray.png is embedded in Go; the SVGs
  // are design sources. None of them need to ship inside the app bundle.
  resourcesExclude: ["icon.png", "*.svg"],
  // Voice search records the microphone from the page, which macOS only lets
  // an app do when its Info.plist explains why.
  macos: {
    infoPlist: {
      NSMicrophoneUsageDescription: "古文赏析语音搜索时录制你的语音并识别为文字。",
    },
  },
});
