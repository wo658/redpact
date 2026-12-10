import { messages } from "./messages";
import type { SkillPlace, SkillState, SkillTarget } from "../api/types";
import type { StateTone } from "./inbox";

// Where the entry skill is, as the Agents page shows it. Redpact never
// writes the skill: where it is missing, the page offers the command that
// installs it (install).

export interface SkillView {
  label: string;
  tone: StateTone;
  install?: true;
  note?: string;
}

const views: Record<SkillState, SkillView> = {
  installed: { label: "Installed", tone: "pass" },
  not_installed: { label: "Not installed", tone: "idle", install: true },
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
