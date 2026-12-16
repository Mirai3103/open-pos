import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import { openPosBrandPlugin } from "../../scripts/vite-brand-plugin";

const backendUrl = process.env.VITE_BACKEND_URL || "http://localhost:8080";

export default defineConfig({
  base: "/guest/",
  plugins: [openPosBrandPlugin(), react(), tailwindcss()],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  server: {
    port: 5174,
    proxy: {
      "/api": {
        target: backendUrl,
        changeOrigin: true,
      },
      "/media": {
        target: backendUrl,
        changeOrigin: true,
      },
    },
  },
});
