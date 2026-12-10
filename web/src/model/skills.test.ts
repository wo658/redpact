import { describe, expect, it } from "vitest";
import type { SkillPlace } from "../api/types";
import { placeName, skillView, targetLabel } from "./skills";

describe("skillView", () => {
  it.each([
    ["installed", { label: "Installed", tone: "pass" }],
    ["not_installed", { label: "Not installed", tone: "idle", install: true }],
    ["no_worktree", { label: "No worktree", tone: "warn", note: "The repository's folder is no longer a worktree" }],
  ] as const)("%s", (state, want) => {
    expect(skillView(state)).toEqual(want);
  });
});

describe("placeName", () => {
  it.each([
    ["user scope", { scope: "user", state: "installed", install: "" }, { name: "User", scope: "all repositories" }],
    [
      "repo scope",
      { scope: "repo", repoId: "r1", repoName: "shop-api", state: "installed", install: "" },
      { name: "shop-api", scope: "repo" },
    ],
    ["repo scope without a name", { scope: "repo", repoId: "r1", state: "installed", install: "" }, { name: "r1", scope: "repo" }],
  ] as [string, SkillPlace, { name: string; scope: string }][])("%s", (_, place, want) => {
    expect(placeName(place)).toEqual(want);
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
