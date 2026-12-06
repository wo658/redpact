import { describe, expect, it } from "vitest";
import type { WorkItem } from "../../api/types";
import { pickRow, type CommitGraphData } from "./graphData";

// Only the fields pickRow reads.
function data(shas: string[], base: string | undefined, owned: string[] = []): CommitGraphData {
  return {
    graph: { repo: "shop", base: "main", commits: [], branches: base ? [{ name: "main", sha: base, checkoutId: null }] : [] },
    rows: shas.map((sha) => ({ sha })),
    owner: (sha: string) => (owned.includes(sha) ? ({ checkoutId: "w1" } as WorkItem) : undefined),
  } as unknown as CommitGraphData;
}

describe("pickRow", () => {
  const cases: { name: string; d: CommitGraphData; selected?: string; want: string | undefined }[] = [
    { name: "keeps a selection that is still a row", d: data(["c", "b", "a"], "b", ["c"]), selected: "a", want: "a" },
    { name: "opens on the first worktree row", d: data(["c", "b", "a"], "a", ["b"]), want: "b" },
    { name: "falls back to the head commit without worktrees", d: data(["c", "b", "a"], "b"), want: "b" },
    { name: "falls back to the head commit when the selection is gone", d: data(["c", "b", "a"], "b"), selected: "x", want: "b" },
    { name: "takes the newest row when the head is not shown", d: data(["c", "b"], "a"), want: "c" },
    { name: "takes the newest row without a base branch", d: data(["c", "b"], undefined), want: "c" },
    { name: "has nothing to pick in an empty graph", d: data([], undefined), want: undefined },
  ];
  for (const c of cases) {
    it(c.name, () => {
      expect(pickRow(c.d, c.selected)).toBe(c.want);
    });
  }
});
