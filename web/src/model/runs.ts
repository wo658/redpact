import { messages } from "./messages";
import type { AgentItem, AgentRecord, AgentRunState } from "../api/types";
import type { StateTone } from "./inbox";

// The agents Redpact started, as the Agents page lists them.

const badges: Record<AgentRunState, { label: string; tone: StateTone }> = {
  running: { label: "Running", tone: "run" },
  exited: { label: "Exited", tone: "idle" },
  // An agent that stopped blocks no merge, so it is grey; red is kept for
  // what does.
  failed: { label: "Failed", tone: "idle" },
  cli_missing: { label: "CLI missing", tone: "warn" },
  not_signed_in: { label: "Not signed in", tone: "warn" },
};

export function runBadge(state: AgentRunState): { label: string; tone: StateTone } {
  return badges[state];
}

// runHint says under the badge what to do about an agent that did not
// finish; "" for one that is running or exited.
export function runHint(r: AgentRecord): string {
  switch (r.state) {
    case "failed":
      return r.exitCode === null ? messages.runs.stoppedOrTimedOut : `Exit code ${r.exitCode}`;
    case "cli_missing":
      return `${r.cli} is not on the runtime's PATH`;
    case "not_signed_in":
      return messages.runs.signInWithClaudeOrStoreA;
    default:
      return "";
  }
}

// elapsed is the time between two instants in its largest units.
export function elapsed(fromIso: string, toIso: string): string {
  const s = Math.max(0, Math.round((Date.parse(toIso) - Date.parse(fromIso)) / 1000));
  if (s < 60) {
    return `${s}s`;
  }
  const m = Math.floor(s / 60);
  if (m < 60) {
    return `${m}m`;
  }
  return `${Math.floor(m / 60)}h ${m % 60}m`;
}

// stopsBy is when Redpact stops a running agent: every agent runs for at
// most the time limit.
export function stopsBy(r: AgentRecord, timeoutMinutes: number): string {
  return new Date(Date.parse(r.startedAt) + timeoutMinutes * 60_000).toISOString();
}

export function newestFirst(records: AgentRecord[]): AgentRecord[] {
  return records.toSorted((a, b) => b.startedAt.localeCompare(a.startedAt) || b.id.localeCompare(a.id));
}

// outputLines turns what an agent said and did into log lines: a tool use
// is its name and what it was given.
export function outputLines(items: AgentItem[]): string[] {
  return items.flatMap((it) => {
    switch (it.kind) {
      case "tool":
        return [[it.tool, it.text].filter(Boolean).join(" ")];
      case "error":
        return [`Error: ${it.text ?? ""}`];
      default:
        return (it.text ?? "").split("\n");
    }
  });
}
