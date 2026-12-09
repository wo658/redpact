import { describe, expect, it } from "vitest";
import { commitOwners } from "./graph";
import type { RepoGraph } from "../api/types";

const c = (sha: string, parents: string[]) => ({ sha, parents, message: sha, author: "a", at: "2026-12-01T00:00:00Z", verdict: null });

describe("commitOwners", () => {
  // m1 - m2 - m3 (main)
  //       \- a1 - a2 (feat/a)
  //  \- b1 (feat/b)
  const graph: RepoGraph = {
    repoId: "r1",
    repo: "r",
    truncated: false,
    base: "main",
    commits: [c("m1", []), c("m2", ["m1"]), c("m3", ["m2"]), c("a1", ["m2"]), c("a2", ["a1"]), c("b1", ["m1"])],
    branches: [
      { name: "main", sha: "m3", checkoutId: null, remote: false },
      { name: "feat/a", sha: "a2", checkoutId: "co-a", remote: false },
      { name: "feat/b", sha: "b1", checkoutId: "co-b", remote: false },
    ],
  };

  it("maps commits only on a tracked branch to its checkout", () => {
    const owners = commitOwners(graph);
    expect(Object.fromEntries(owners)).toEqual({ a1: "co-a", a2: "co-a", b1: "co-b" });
  });

  // m1 - m2 - m3 ------ m4 (main, merge of feat/a)
  //       \- a1 - a2 -/ (feat/a)
  it("keeps a merged branch's head with its checkout, so its tabs stay reachable", () => {
    const merged: RepoGraph = {
      ...graph,
      commits: [...graph.commits, c("m4", ["m3", "a2"])],
      branches: [
        { name: "main", sha: "m4", checkoutId: null, remote: false },
        { name: "feat/a", sha: "a2", checkoutId: "co-a", remote: false },
        // A worktree with no commit of its own sits on the base's head, which stays the base's.
        { name: "feat/new", sha: "m4", checkoutId: "co-new", remote: false },
      ],
    };
    expect(Object.fromEntries(commitOwners(merged))).toEqual({ a2: "co-a" });
  });
});
