/// <reference types="vitest/config" />
import { defineConfig } from "vite";
import { fileURLToPath } from "node:url";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  server: { headers: { "Content-Security-Policy": "frame-src 'self'; frame-ancestors 'self'" } },
  test: { environment: "jsdom", setupFiles: "./src/test-setup.ts" },
});
