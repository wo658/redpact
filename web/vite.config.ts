/// <reference types="vitest/config" />
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { materialIcons } from "./tools/material-icons";
import { sdkClassName } from "./tools/sdk-class-names";

export default defineConfig({
  plugins: [materialIcons(), react(), tailwindcss()],
  build: { rollupOptions: { input: ["index.html", "signin.html"] } },
  css: {
    modules: { generateScopedName: sdkClassName },
  },
  // The runtime serves the app with this policy (decision 0026): a report's
  // frame may hold only this origin's pages. The dev server matches it.
  server: { headers: { "Content-Security-Policy": "frame-src 'self'; frame-ancestors 'self'" } },
  test: {
    environment: "jsdom",
    // Report documents inline this stylesheet as text.
    css: { include: [/scrollbars\.css/] },
    setupFiles: ["src/test-setup.ts"],
    // The SDK's components import their CSS modules, which Node cannot load.
    server: { deps: { inline: ["@openai/apps-sdk-ui"] } },
  },
});
