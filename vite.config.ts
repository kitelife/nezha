import { fileURLToPath, URL } from "node:url";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  resolve: {
    // The vendored Arc components import shared tokens through the "@/" alias.
    alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
  },
  server: {
    // `mygo dev` loads this address (devUrl in mygo.config.ts).
    host: "127.0.0.1",
    port: 1420,
    strictPort: true,
    watch: {
      // The MyGo development app and packaged builds are not page sources.
      ignored: ["**/.mygo/**", "**/build/**"],
    },
  },
});
