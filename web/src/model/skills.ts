import type { SkillAgent, SkillTarget } from "../api/types";

// Where the entry skill is, as Settings shows it. Redpact never writes the
// skill: where it is missing, Settings offers the command that installs it.

export interface SkillSummary {
  label: string;
  state: string;
  // install: the command that installs the skill for you, when you lack it.
  install?: string;
  // repos: which repositories hold their own copy, when you lack it.
  repos?: string;
}

// skillSummary says whether a coding agent finds the skill. The copy
// installed for the person covers every repository, so a repository's own
// copy is named only when that one is missing.
export function skillSummary(agent: SkillAgent): SkillSummary {
  const label = targetLabel(agent.target);
  const user = agent.places.find((p) => p.scope === "user");
  if (user?.state === "installed") {
    return { label, state: "Installed for you" };
  }
  const installed = agent.places.filter((p) => p.scope === "repo" && p.state === "installed").map((p) => p.repoName ?? p.repoId ?? "");
  const repos = installed.length > 0 ? `Installed in ${installed.join(", ")}` : "Not installed in any repository";
  return user?.install
    ? { label, state: "Not installed for you", install: user.install, repos }
    : { label, state: "Not installed for you", repos };
}

export function targetLabel(t: SkillTarget): string {
  return t === "claude" ? "Claude Code" : "Codex";
}
