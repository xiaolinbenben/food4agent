import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  base: "/admin/",
  plugins: [react()],
  server: {
    port: 5173,
    host: "0.0.0.0",
    proxy: {
      "^/backend-api(?:/|[?]|$)": "http://127.0.0.1:8888",
      "/healthz": "http://127.0.0.1:8888",
    },
  },
  build: {
    outDir: "../server/web/dist/admin",
    emptyOutDir: true,
  },
});
