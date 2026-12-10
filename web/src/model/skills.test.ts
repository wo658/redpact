import { describe, expect, it } from "vitest";
import type { SkillAgent, SkillPlace } from "../api/types";
import { skillSummary, targetLabel } from "./skills";

const user = (state: SkillPlace["state"]): SkillPlace => ({ scope: "user", state, install: "npx skills add … -g" });
const repo = (name: string, state: SkillPlace["state"]): SkillPlace => ({
  scope: "repo",
  repoId: name,
  repoName: name,
  state,
  install: "npx skills add …",
});

describe("skillSummary", () => {
  it.each([
    [
      "installed for you: every repository has it",
      { target: "claude", places: [user("installed"), repo("shop-api", "not_installed")] },
      { label: "Claude Code", state: "Installed for you" },
    ],
    [
      "missing for you, in no repository",
      { target: "codex", places: [user("not_installed"), repo("shop-api", "not_installed"), repo("web", "no_worktree")] },
      { label: "Codex", state: "Not installed for you", install: "npx skills add … -g", repos: "Not installed in any repository" },
    ],
    [
      "missing for you, in some repositories",
      { target: "codex", places: [user("not_installed"), repo("shop-api", "installed"), repo("web", "installed")] },
      { label: "Codex", state: "Not installed for you", install: "npx skills add … -g", repos: "Installed in shop-api, web" },
    ],
    [
      "no user place",
      { target: "codex", places: [] },
      { label: "Codex", state: "Not installed for you", repos: "Not installed in any repository" },
    ],
  ] as [string, SkillAgent, ReturnType<typeof skillSummary>][])("%s", (_, agent, want) => {
    expect(skillSummary(agent)).toEqual(want);
  });
});

describe("targetLabel", () => {
  it.each([
    ["claude", "Claude Code"],
    ["codex", "Codex"],
  ] as const)("%s", (target, want) => {
    expect(targetLabel(target)).toBe(want);
  });
});
