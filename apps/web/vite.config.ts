import path from "node:path";
import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { publishedCases } from "./src/geo/routes";
import { parseConsolePath } from "./src/console/paths";


// Publish only reviewed case slugs so direct requests for missing cases return 404.
function geoCasePages(): Plugin {
  return {
    name: "geo-case-pages",
    enforce: "post",
    generateBundle(_, bundle) {
      const index = bundle["index.html"];
      if (!index || index.type !== "asset") return;
      for (const item of publishedCases) {
        if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(item.slug)) this.error("GEO 案例路径无效");
        this.emitFile({ type: "asset", fileName: `geo/cases/${item.slug}/index.html`, source: index.source });
      }
    },
  };
}

export default defineConfig({
  base: "/",
  plugins: [geoCasePages(), react(), tailwindcss()],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "src"),
    },
  },
  server: {
    port: 3000,
    host: "0.0.0.0",
    proxy: {
      "^/wiki(?:/|[?]|$)": "http://127.0.0.1:8888",
      "/assets/": "http://127.0.0.1:8888",
      "^/backend-api(?:/|[?]|$)": "http://127.0.0.1:8888",
      "^/api/(?!docs/?(?:[?]|$))[^?]": "http://127.0.0.1:8888",
      "/registry/": "http://127.0.0.1:8888",
      "^/skills/[^/]+/\\.well-known/agent-skills/": "http://127.0.0.1:8888",
      "/.well-known/agent-skills/": "http://127.0.0.1:8888",
      "^/effect/[0-9a-fA-F]{16}/?$": "http://127.0.0.1:8888",
      "/healthz": "http://127.0.0.1:8888",
      "^/skill/[^/]+$": "http://127.0.0.1:8888",
      "^/[a-z0-9][a-z0-9-]{0,31}/skills": {
        target: "http://127.0.0.1:8888",
        bypass(req) {
          const pathname = (req.url ?? "").split("?")[0];
          if (parseConsolePath(pathname)) return pathname;
        },
      },
    },
  },
  build: {
    rollupOptions: {
      input: ["index.html", "wiki/index.html"],
    },
    outDir: "../server/web/dist/public",
    emptyOutDir: true,
  },
});
