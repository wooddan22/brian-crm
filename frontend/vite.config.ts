import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  test: {
    environment: "jsdom",
    globals: true,
  },
  server: {
    proxy: {
      "/api": process.env.VITE_API_PROXY_TARGET ?? "http://127.0.0.1:8080",
      "/healthz": process.env.VITE_API_PROXY_TARGET ?? "http://127.0.0.1:8080",
      "/schema": process.env.VITE_API_PROXY_TARGET ?? "http://127.0.0.1:8080",
    },
  },
});
