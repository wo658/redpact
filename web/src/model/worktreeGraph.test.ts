import { describe, expect, it } from "vitest";
import { scopeTo, withWorkingChanges, wipOwner } from "./worktreeGraph";
import type { RepoGraph } from "../api/types";

const c = (sha: string, parents: string[], at: string) => ({ sha, parents, message: sha, author: "dev", at, verdict: null });

// m1 - m2 (main); a1 off m1 (feat/a, co-a); b1 off m2 (feat/b, co-b)
const graph: RepoGraph = {
  repoId: "r1",
  repo: "r",
  truncated: false,
  base: "main",
  commits: [
    c("b1", ["m2"], "2026-12-01T11:30:00Z"),
    c("a1", ["m1"], "2026-12-01T11:00:00Z"),
    c("m2", ["m1"], "2026-12-01T10:30:00Z"),
    c("m1", [], "2026-12-01T10:00:00Z"),
  ],
  branches: [
    { name: "main", sha: "m2", checkoutId: null, remote: false },
    { name: "feat/a", sha: "a1", checkoutId: "co-a", remote: false },
    { name: "feat/b", sha: "b1", checkoutId: "co-b", remote: false },
  ],
};

describe("withWorkingChanges", () => {
  it("adds a working-changes row on top of each dirty worktree's branch, newest first", () => {
    const got = withWorkingChanges(graph, [
      { checkoutId: "co-a", uncommitted: { files: 2, insertions: 5, deletions: 1, at: "2026-12-01T12:00:00Z" } },
      { checkoutId: "co-b", uncommitted: null },
    ]);
    expect(got.commits.map((x) => x.sha)).toEqual(["wip:co-a", "b1", "a1", "m2", "m1"]);
    expect(got.commits[0]).toMatchObject({ parents: ["a1"], message: "Working changes", author: "" });
    expect(wipOwner("wip:co-a")).toBe("co-a");
    expect(wipOwner("a1")).toBeNull();
  });
});

describe("withWorkingChanges with old files", () => {
  it("keeps the row above its head when the files changed before the head commit", () => {
    const got = withWorkingChanges(graph, [
      { checkoutId: "co-a", uncommitted: { files: 1, insertions: 1, deletions: 0, at: "2026-12-01T09:00:00Z" } },
    ]);
    const shas = got.commits.map((x) => x.sha);
    expect(shas.indexOf("wip:co-a")).toBe(shas.indexOf("a1") - 1);
  });
});

describe("scopeTo with remotes", () => {
  it("keeps origin refs of the base and of the scoped branch", () => {
    const withRemotes: RepoGraph = {
      ...graph,
      commits: [c("r1", ["m2"], "2026-12-01T12:30:00Z"), ...graph.commits],
      branches: [
        ...graph.branches,
        { name: "origin/main", sha: "r1", checkoutId: null, remote: true },
        { name: "origin/feat/a", sha: "a1", checkoutId: null, remote: true },
        { name: "origin/feat/b", sha: "b1", checkoutId: null, remote: true },
      ],
    };
    const got = scopeTo(withRemotes, "co-a");
    expect(got.branches.map((b) => b.name)).toEqual(["main", "feat/a", "origin/main", "origin/feat/a"]);
    expect(got.commits.map((x) => x.sha)).toEqual(["r1", "a1", "m2", "m1"]);
  });
});

describe("scopeTo", () => {
  it("keeps the base branch and one worktree's branch, dropping the others", () => {
    const withWip = withWorkingChanges(graph, [
      { checkoutId: "co-a", uncommitted: { files: 1, insertions: 1, deletions: 0, at: "2026-12-01T12:00:00Z" } },
    ]);
    const got = scopeTo(withWip, "co-a");
    expect(got.commits.map((x) => x.sha)).toEqual(["wip:co-a", "a1", "m2", "m1"]);
    expect(got.branches.map((b) => b.name)).toEqual(["main", "feat/a"]);
  });
});
