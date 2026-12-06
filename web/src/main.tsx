import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { createHttpClient, type Client } from "./api/client";
import { usesRuntime } from "./api/mode";
import { ClientProvider } from "./api/provider";
import { applyTextScale, storedTextScale } from "./features/settings/textScale";
import { applyTheme, storedTheme } from "./features/settings/theme";
import "./index.css";

// The mock is loaded only when used, so a runtime build does not carry it.
async function pickClient(): Promise<Client> {
  if (usesRuntime(import.meta.env)) {
    return createHttpClient();
  }
  const { createMockClient } = await import("./mock/client");
  return createMockClient();
}

applyTextScale(storedTextScale());
applyTheme(storedTheme());

pickClient().then((client) =>
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      <ClientProvider client={client}>
        <App />
      </ClientProvider>
    </StrictMode>,
  ),
);
