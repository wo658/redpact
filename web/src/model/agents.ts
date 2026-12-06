import { messages } from "./messages";
import type { AgentRecord, AgentRole } from "../api/types";

// A conversation with an ask agent (decision 0018): the questions of one
// session, oldest first. Each question is one agent start.
export interface Conversation {
  session: string;
  turns: AgentRecord[];
}

// conversations groups a worktree's agents of role, ask (0018) or setup
// (0021), by session, the newest conversation first. Other roles are left
// out.
export function conversations(records: AgentRecord[], role: AgentRole = "ask"): Conversation[] {
  const bySession = new Map<string, AgentRecord[]>();
  for (const r of records) {
    if (r.role !== role || !r.session) {
      continue;
    }
    bySession.set(r.session, [...(bySession.get(r.session) ?? []), r]);
  }
  const list = [...bySession].map(([session, turns]) => ({
    session,
    turns: turns.toSorted((a, b) => a.startedAt.localeCompare(b.startedAt) || a.id.localeCompare(b.id)),
  }));
  const last = (c: Conversation) => c.turns[c.turns.length - 1].startedAt;
  return list.toSorted((a, b) => last(b).localeCompare(last(a)));
}

// working is the agent of a worktree that is still running, of any role:
// one runs per worktree at a time (0011).
export function working(records: AgentRecord[]): AgentRecord | undefined {
  return records.find((r) => r.state === "running");
}

// endText says why an answer ended early; "" for one that finished.
export function endText(r: AgentRecord): string {
  switch (r.state) {
    case "running":
    case "exited":
      return "";
    case "cli_missing":
      return messages.agents.cliMissing;
    case "not_signed_in":
      return messages.agents.signInRequired;
    default:
      return r.exitCode === null ? messages.agents.answerStopped : `The agent ended with exit code ${r.exitCode}.`;
  }
}

// askRefusal is a refused question in a reader's words.
export function askRefusal(code: string): string {
  switch (code) {
    case "no_report":
      return messages.agents.summaryMissing;
    case "agent_running":
      return messages.agents.agentBusy;
    case "not_supported":
      return messages.agents.sandboxUnavailable;
    case "invalid_request":
      return messages.agents.invalidQuestion;
    case "not_found":
      return messages.agents.unknownWorktree;
    case "shutting_down":
      return messages.agents.shuttingDown;
    default:
      return messages.runtimeRefused(code);
  }
}
