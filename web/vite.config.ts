import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  // The app is embedded in the Go binary and served from the same machine, so one 900 kB script is fine.
  build: { chunkSizeWarningLimit: 1000 },
  // Open to the local network, to try the page on a phone. Port 80, so the address needs no port.
  // The server refuses a write if its Host is not the one the browser sees, so the proxy keeps it.
  server: {
    host: true,
    port: 80,
    // The port of `just dev-server`, not the one where `witt serve` has the real notes.
    proxy: Object.fromEntries(
      ["/api", "/login", "/signup", "/logout", "/invite"].map((path) => [path, { target: "http://127.0.0.1:8081", changeOrigin: false }]),
    ),
  },
});
