import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// In development, the Go API (`newswatcher serve`) listens on 127.0.0.1:8080.
// In production, `web/dist` is embedded into the Go binary via `go:embed`.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      "/api": {
        target: "http://127.0.0.1:8080",
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    sourcemap: false,
    target: "es2022",
  },
});
