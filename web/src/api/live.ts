import { useEffect } from "react";
import { useSWRConfig } from "swr";
import { useClient } from "./context";
import type { RuntimeEvent } from "./types";

// What each runtime event changed, as the cache keys of api/queries.ts. An
// event refreshes only those, so a test printing many log lines does not make
// every screen ask the runtime again. A commit's data never appears here: it
// does not change.

// Mutate is SWR's mutate narrowed to what applyEvent needs: refresh the keys
// that match, or, given update, change them in place without asking again.
// A refresh may answer with a promise that ends when the keys were fetched.
export type Mutate = (match: (key: unknown) => boolean, update?: (old: unknown) => unknown) => Promise<unknown> | void;

type Prefix = readonly string[];

function startsWith(prefix: Prefix) {
  return (key: unknown) => Array.isArray(key) && prefix.every((part, i) => key[i] === part);
}

// refreshFor lists the key prefixes an event made stale.
function refreshFor(e: RuntimeEvent): Prefix[] {
  switch (e.type) {
    case "run.queued":
    case "run.started":
      return [["work"], ["inbox"], ["checkout", e.checkoutId], ["run", e.runId]];
    case "test.started":
    case "test.finished":
      return [["run", e.runId]];
    case "test.log":
      return [];
    case "run.finished":
      // The logs are complete now; fetch them whole once.
      // The report's facts name the last finished run and its verdict.
      return [["work"], ["inbox"], ["checkout", e.checkoutId], ["run", e.runId], ["run-log", e.runId], ["report", e.checkoutId]];
    case "report.updated":
      return [["work"], ["inbox"], ["checkout", e.checkoutId], ["report", e.checkoutId]];
    case "diagram.updated":
      return [["diagram", e.projectId]];
    case "checkout.changed":
      // A commit adds to the graph and moves where checkouts stand.
      if (e.checkoutId) {
        return [["repo-graph"], ["work"], ["inbox"], ["checkout", e.checkoutId], ["report", e.checkoutId], ["changes", e.checkoutId]];
      }
      return [["repo-graph"], ["work"], ["inbox"], ["checkout"], ["report"], ["changes"]];
    case "merge.state":
      // A merge adds commits to the base branch. When one starts, every
      // delivery behind it in the queue moves up, so each checkout's place
      // is stale.
      return [["repo-graph"], ["work"], ["inbox"], ["checkout"], ["report", e.checkoutId]];
    case "agent.started":
      return [["inbox"], ["agents", e.checkoutId], ["project-agents"]];
    case "agent.finished":
      // The output is complete now; fetch it whole once.
      return [["inbox"], ["agents", e.checkoutId], ["agent-output", e.agentId], ["project-agents"]];
    case "agent.output":
      return [];
  }
}

export function applyEvent(e: RuntimeEvent, mutate: Mutate): void {
  if (e.type === "test.log") {
    // Lines arrive whole; add them to the log if a screen has it open.
    mutate(startsWith(["run-log", e.runId, e.test]), (old) => (typeof old === "string" ? old + e.text : old));
    return;
  }
  if (e.type === "agent.output") {
    // Likewise what an agent says, while a screen shows it.
    mutate(startsWith(["agent-output", e.agentId]), (old) => (Array.isArray(old) ? [...old, ...e.items] : old));
    return;
  }
  for (const prefix of refreshFor(e)) {
    mutate(startsWith(prefix));
  }
}

// gathered applies events like applyEvent, but asks for each stale key once
// per burst and never while its last refresh is still under way. A merge
// sends a dozen events within seconds, and a refresh drops the answer of the
// one before it, so refreshing on each would show nothing until the last
// event. It waits for quietMs without an event, and never longer than
// limitMs after the first.
export function gathered(mutate: Mutate, quietMs = 120, limitMs = 600): (e: RuntimeEvent) => void {
  const stale = new Map<string, Prefix>();
  // Prefixes being fetched, and whether an event made them stale meanwhile.
  const busy = new Map<string, boolean>();
  let quiet: ReturnType<typeof setTimeout> | undefined;
  let limit: ReturnType<typeof setTimeout> | undefined;
  const refresh = (id: string, prefix: Prefix) => {
    if (busy.has(id)) {
      busy.set(id, true);
      return;
    }
    busy.set(id, false);
    const done = () => {
      const again = busy.get(id);
      busy.delete(id);
      if (again) {
        refresh(id, prefix);
      }
    };
    Promise.resolve(mutate(startsWith(prefix))).then(done, done);
  };
  const flush = () => {
    clearTimeout(quiet);
    clearTimeout(limit);
    limit = undefined;
    const prefixes = [...stale];
    stale.clear();
    for (const [id, prefix] of prefixes) {
      refresh(id, prefix);
    }
  };
  return (e) => {
    if (e.type === "test.log" || e.type === "agent.output") {
      applyEvent(e, mutate);
      return;
    }
    for (const prefix of refreshFor(e)) {
      stale.set(prefix.join("\u0000"), prefix);
    }
    if (stale.size === 0) {
      return;
    }
    clearTimeout(quiet);
    quiet = setTimeout(flush, quietMs);
    limit ??= setTimeout(flush, limitMs);
  };
}

// LiveUpdates holds the app's one subscription to runtime events and applies
// each to the cache. ClientProvider renders it once.
export function LiveUpdates() {
  const client = useClient();
  const { mutate } = useSWRConfig();
  useEffect(
    () =>
      client.subscribe(
        gathered((match, update) => {
          if (update) {
            void mutate(match, update, { revalidate: false });
            return;
          }
          return mutate(match);
        }),
      ),
    [client, mutate],
  );
  return null;
}
