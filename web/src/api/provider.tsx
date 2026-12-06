import type { ReactNode } from "react";
import { SWRConfig } from "swr";
import type { Client } from "./client";
import { ClientContext } from "./context";
import { LiveUpdates } from "./live";

// ClientProvider gives the screens a client and a cache of its answers, and
// keeps that cache current from runtime events. Each provider starts its own
// cache, so tests with fresh mock data never see another test's answers.
export function ClientProvider({ client, children }: { client: Client; children: ReactNode }) {
  return (
    <ClientContext.Provider value={client}>
      <SWRConfig value={{ provider: () => new Map() }}>
        <LiveUpdates />
        {children}
      </SWRConfig>
    </ClientContext.Provider>
  );
}
