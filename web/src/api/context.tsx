import { createContext, useContext } from "react";
import type { Client } from "./client";

export const ClientContext = createContext<Client | null>(null);

// useClient is for calls that change something (retest, deliver); screens
// read data through the hooks in api/queries.ts.
export function useClient(): Client {
  const c = useContext(ClientContext);
  if (!c) {
    throw new Error("ClientContext is missing");
  }
  return c;
}
