import { messages } from "./messages";
import type { SkillPlace, SkillState, SkillTarget } from "../api/types";
import type { StateTone } from "./inbox";

// The connector skill's installs (decision 0010), as the Agents page shows
// them. An install never overwrites a file Redpact did not write, so a
// conflict offers no button, only what to do.

export interface SkillView {
  label: string;
  tone: StateTone;
  action?: "Install" | "Update";
  note?: string;
}

const views: Record<SkillState, SkillView> = {
  installed: { label: "Installed", tone: "pass" },
  update_available: { label: "Update available", tone: "run", action: "Update" },
  not_installed: { label: "Not installed", tone: "idle", action: "Install" },
  conflict: { label: "Conflict", tone: "warn", note: messages.skills.fileConflict },
  not_supported: { label: "Not supported", tone: "idle" },
  no_worktree: { label: "No worktree", tone: "warn", note: messages.skills.missingWorktree },
};

export function skillView(state: SkillState): SkillView {
  return views[state];
}

// placeName names an install target: the person's user scope, or one
// repository.
export function placeName(p: SkillPlace): { name: string; scope: string } {
  if (p.scope === "user") {
    return { name: "User", scope: "all repositories" };
  }
  return { name: p.repoName ?? p.repoId ?? "", scope: "repo" };
}

export function targetLabel(t: SkillTarget): string {
  return t === "claude" ? "Claude Code" : "Codex";
}

// installRefusal is a refused install in a reader's words.
export function installRefusal(code: string): string {
  switch (code) {
    case "skill_conflict":
      return messages.skills.moveFile;
    case "no_worktree":
      return messages.skills.worktreeGone;
    case "not_supported":
      return messages.skills.unsupportedAgent;
    case "not_found":
      return messages.skills.unknownRepository;
    default:
      return messages.runtimeRefused(code);
  }
}
