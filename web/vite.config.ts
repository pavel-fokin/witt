import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  // The app is embedded in the Go binary and served from the same machine, so one 900 kB script is fine.
  build: { chunkSizeWarningLimit: 1000 },
  // The port of `just dev-server`, not the one where `witt serve` has the real notes.
  server: {
    proxy: { "/api": "http://127.0.0.1:8081" },
  },
});
