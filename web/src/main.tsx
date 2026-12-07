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
async function pickClient(): Promise<{ client: Client; sample: boolean }> {
  if (usesRuntime(import.meta.env)) {
    return { client: createHttpClient(), sample: false };
  }
  const { createMockClient } = await import("./mock/client");
  return { client: createMockClient(), sample: true };
}

applyTextScale(storedTextScale());
applyTheme(storedTheme());

pickClient().then(({ client, sample }) =>
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      <ClientProvider client={client}>
        <App sample={sample} />
      </ClientProvider>
    </StrictMode>,
  ),
);
