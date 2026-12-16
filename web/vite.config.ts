import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// En dev, l'API Go (`newswatcher serve`) écoute sur 127.0.0.1:8080.
// En prod, `web/dist` est embarqué dans le binaire Go via `go:embed`.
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
