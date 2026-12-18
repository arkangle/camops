import { fileURLToPath, URL } from "node:url";
import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import tailwindcss from "@tailwindcss/vite";
import { govue } from "../../govue/web/vite-plugin.js";

// No Caddy here: the dev server proxies the API, so the browser sees one origin.
export default defineConfig({
  plugins: [vue(), tailwindcss(), govue()],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  server: {
    host: true,
    port: 5173,
    allowedHosts: ["rivendell.local"],
    proxy: {
      "/api": process.env.API_PROXY ?? "http://app:8080",
    },
  },
});
