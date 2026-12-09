import { describe, expect, it } from "vitest";
import { aheadBehind, remoteOnlyCommits, remoteStatus, unpushedCommits } from "./remote";
import type { RepoGraph } from "../api/types";

const c = (sha: string, parents: string[]) => ({ sha, parents, message: sha, author: "dev", at: "2026-12-01T00:00:00Z", verdict: null });

// m1 - m2 (main) - r1 - r2 (origin/main, teammates' pushes)
//   \- a1 - a2 (feat/a; origin/feat/a is at a1)
//   \- b1 (feat/b, never pushed)
const graph: RepoGraph = {
  repoId: "r1",
  repo: "r",
  truncated: false,
  base: "main",
  commits: [c("r2", ["r1"]), c("r1", ["m2"]), c("a2", ["a1"]), c("a1", ["m1"]), c("b1", ["m1"]), c("m2", ["m1"]), c("m1", [])],
  branches: [
    { name: "main", sha: "m2", checkoutId: null, remote: false },
    { name: "origin/main", sha: "r2", checkoutId: null, remote: true },
    { name: "feat/a", sha: "a2", checkoutId: "co-a", remote: false },
    { name: "origin/feat/a", sha: "a1", checkoutId: null, remote: true },
    { name: "feat/b", sha: "b1", checkoutId: "co-b", remote: false },
  ],
};

describe("aheadBehind", () => {
  it("counts commits only on each side", () => {
    expect(aheadBehind(graph, "a2", "m2")).toEqual({ ahead: 2, behind: 1 });
    expect(aheadBehind(graph, "m2", "r2")).toEqual({ ahead: 0, behind: 2 });
    expect(aheadBehind(graph, "m2", "m2")).toEqual({ ahead: 0, behind: 0 });
  });
});

describe("remoteOnlyCommits", () => {
  it("finds commits no local branch has", () => {
    expect([...remoteOnlyCommits(graph)].toSorted()).toEqual(["r1", "r2"]);
  });
});

describe("remoteStatus", () => {
  it("compares a local branch with its origin ref", () => {
    expect(remoteStatus(graph, "main")).toEqual({ upstream: "origin/main", ahead: 0, behind: 2 });
    expect(remoteStatus(graph, "feat/a")).toEqual({ upstream: "origin/feat/a", ahead: 1, behind: 0 });
  });

  it("reports a branch that was never pushed", () => {
    expect(remoteStatus(graph, "feat/b")).toEqual({ upstream: null, ahead: 1, behind: 0 });
  });
});

describe("unpushedCommits", () => {
  const cases: { name: string; graph: RepoGraph; want: string[] }[] = [
    { name: "finds local commits that no remote ref has", graph, want: ["a2", "b1"] },
    {
      name: "marks nothing when the repository has no remote refs",
      graph: { ...graph, branches: graph.branches.filter((b) => !b.remote) },
      want: [],
    },
  ];
  for (const t of cases) {
    it(t.name, () => {
      expect([...unpushedCommits(t.graph)].toSorted()).toEqual(t.want);
    });
  }
});
