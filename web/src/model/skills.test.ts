import { describe, expect, it } from "vitest";
import type { SkillPlace } from "../api/types";
import { installRefusal, placeName, skillView, targetLabel } from "./skills";

describe("skillView", () => {
  it.each([
    ["installed", { label: "Installed", tone: "pass" }],
    ["update_available", { label: "Update available", tone: "run", action: "Update" }],
    ["not_installed", { label: "Not installed", tone: "idle", action: "Install" }],
    ["conflict", { label: "Conflict", tone: "warn", note: "Not written by Redpact: move it away, then install" }],
    ["not_supported", { label: "Not supported", tone: "idle" }],
    ["no_worktree", { label: "No worktree", tone: "warn", note: "The repository's folder is no longer a worktree" }],
  ] as const)("%s", (state, want) => {
    expect(skillView(state)).toEqual(want);
  });
});

describe("placeName", () => {
  it.each([
    ["user scope", { scope: "user", state: "installed" }, { name: "User", scope: "all repositories" }],
    ["repo scope", { scope: "repo", repoId: "r1", repoName: "shop-api", state: "installed" }, { name: "shop-api", scope: "repo" }],
    ["repo scope without a name", { scope: "repo", repoId: "r1", state: "installed" }, { name: "r1", scope: "repo" }],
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

describe("installRefusal", () => {
  it.each([
    ["skill_conflict", "A file Redpact did not write is in the way; move it away, then install."],
    ["no_worktree", "The repository's folder is no longer a worktree."],
    ["not_supported", "Redpact cannot install for this agent yet."],
    ["not_found", "The runtime no longer knows this repository."],
    ["boom", "The runtime refused: boom"],
  ])("%s", (code, want) => {
    expect(installRefusal(code)).toBe(want);
  });
});
