import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    dedupe: ["react", "react-dom", "i18next", "react-i18next", "react-router-dom"],
  },
  server: {
    proxy: {
      "/api": "http://localhost:8080",
      "/kc": {
        target: "http://localhost:8081",
        changeOrigin: true,
        rewrite: (path) => path.replace(/^\/kc/, ""),
      },
    },
  },
});
