import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// In development the UI runs on Vite and proxies API calls to a local
// `skpanel serve --dev` instance.
export default defineConfig({
  plugins: [react()],
  build: {
    outDir: "dist",
    emptyOutDir: true,
    // Keep the CSP strict: no inline module-preload polyfill script.
    modulePreload: { polyfill: false },
  },
  server: {
    proxy: {
      "/api": { target: "https://127.0.0.1:8443", secure: false },
      "/healthz": { target: "https://127.0.0.1:8443", secure: false },
    },
  },
});
