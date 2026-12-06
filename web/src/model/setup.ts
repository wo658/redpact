import { messages } from "./messages";
import type { Checkout, Repo, SetupCheck } from "../api/types";

// setupStatus is the sidebar's word beside Set up: how many repositories
// still have no settings file, or nothing once all of them do.
export function setupStatus(tests: { found: boolean }[]): { word: string; tone: "warn" } | null {
  const missing = tests.filter((t) => !t.found).length;
  if (missing === 0) {
    return null;
  }
  return { word: missing === 1 ? "1 repo" : `${missing} repos`, tone: "warn" };
}

// setupCheckout is the worktree a repository is set up in (decision 0021
// works on a checkout): its own folder, else one on its base branch, else
// any the runtime knows.
export function setupCheckout(repo: Repo, checkouts: Checkout[]): Checkout | undefined {
  const own = checkouts.filter((c) => c.repoId === repo.id);
  return own.find((c) => c.path === repo.path) ?? own.find((c) => c.branch === repo.base) ?? own[0];
}

// A setup agent proposes settings by putting the whole settings file in a
// fenced block tagged redpact-settings. The page shows each such block with
// buttons that check and apply it.
export type AnswerPart = { kind: "text"; text: string } | { kind: "settings"; text: string };

const BLOCK = /```redpact-settings[^\S\n]*\n([\s\S]*?)\n?```/g;

// splitAnswer cuts an answer into its prose and its proposals, in order.
export function splitAnswer(text: string): AnswerPart[] {
  const parts: AnswerPart[] = [];
  let at = 0;
  for (const m of text.matchAll(BLOCK)) {
    if (m.index > at) {
      parts.push({ kind: "text", text: text.slice(at, m.index) });
    }
    parts.push({ kind: "settings", text: m[1].trim() });
    at = m.index + m[0].length;
  }
  if (at < text.length) {
    parts.push({ kind: "text", text: text.slice(at) });
  }
  return parts;
}

// proposals are the settings files an answer proposes.
export function proposals(text: string): string[] {
  return splitAnswer(text).flatMap((p) => (p.kind === "settings" ? [p.text] : []));
}

// setupRefusal is a refused check or apply in a reader's words.
export function setupRefusal(code: string): string {
  switch (code) {
    case "settings_invalid":
      return messages.setup.unreadableSettings;
    case "not_supported":
      return messages.setup.unsupportedSettings;
    case "not_checked":
      return messages.setup.checkRequired;
    case "check_failed":
      return messages.setup.failedCheck;
    case "settings_exist":
      return messages.setup.replaceRequired;
    case "not_found":
      return messages.setup.unknownWorktree;
    default:
      return messages.runtimeRefused(code);
  }
}

// checkReport is a check result as the next question, so the agent fixes the
// proposal.
export function checkReport(proposal: number, r: SetupCheck): string {
  const lines = [`Check of proposal ${proposal}: ${r.state}.`];
  for (const t of r.tests) {
    if (t.result === "passed") {
      continue;
    }
    lines.push(`- ${t.name} (\`${t.command}\`): ${t.result}, exit ${t.exitCode}${t.detail ? `, ${t.detail}` : ""}`);
    if (t.logTail) {
      lines.push("```", t.logTail.split("\n").slice(-20).join("\n"), "```");
    }
  }
  lines.push(...r.warnings.map((w) => `Warning: ${w}`));
  lines.push(messages.setup.repairPrompt);
  return lines.join("\n").slice(0, 7500);
}

// questionText is a question as its bubble shows it: a check sent back by
// checkReport keeps its headline and failing tests, not their logs.
export function questionText(message: string): string {
  if (!message.startsWith("Check of proposal ")) {
    return message;
  }
  return message
    .split("\n")
    .filter((line, i) => i === 0 || line.startsWith("- "))
    .join("\n");
}
