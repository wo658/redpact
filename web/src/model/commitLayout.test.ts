import { describe, expect, it } from "vitest";
import { layoutCommits } from "./commitLayout";

const c = (sha: string, parents: string[]) => ({ sha, parents });

describe("layoutCommits", () => {
  it("puts a branch on its own lane and joins it back at the fork commit", () => {
    // m1 - m2 - m3 (main), a1 branches from m2. Newest first: m3, a1, m2, m1.
    const rows = layoutCommits([c("m3", ["m2"]), c("a1", ["m2"]), c("m2", ["m1"]), c("m1", [])]);
    expect(rows.map((r) => [r.sha, r.col])).toEqual([
      ["m3", 0],
      ["a1", 1],
      ["m2", 0],
      ["m1", 0],
    ]);
    expect(rows.map((r) => r.edges)).toEqual([
      [{ from: 0, to: 0 }],
      [
        { from: 0, to: 0 },
        { from: 1, to: 0 },
      ],
      [{ from: 0, to: 0 }],
      [],
    ]);
  });

  it("opens a lane for a merge's second parent", () => {
    // M merges x1 into main; x1 branched from m1. Newest first: M, m2, x1, m1.
    const rows = layoutCommits([c("M", ["m2", "x1"]), c("m2", ["m1"]), c("x1", ["m1"]), c("m1", [])]);
    expect(rows.map((r) => [r.sha, r.col])).toEqual([
      ["M", 0],
      ["m2", 0],
      ["x1", 1],
      ["m1", 0],
    ]);
    expect(rows.map((r) => r.edges)).toEqual([
      [
        { from: 0, to: 0 },
        { from: 0, to: 1 },
      ],
      [
        { from: 0, to: 0 },
        { from: 1, to: 1 },
      ],
      [
        { from: 0, to: 0 },
        { from: 1, to: 0 },
      ],
      [],
    ]);
  });

  it("keeps a reserved branch in lane 0 even when newer commits come first", () => {
    // a1 (newest) branches from m2; main's head is m2.
    const rows = layoutCommits([c("a1", ["m2"]), c("m2", ["m1"]), c("m1", [])], ["m2"]);
    expect(rows.map((r) => [r.sha, r.col])).toEqual([
      ["a1", 1],
      ["m2", 0],
      ["m1", 0],
    ]);
    expect(rows[0].edges).toEqual([
      { from: 0, to: 0 },
      { from: 1, to: 0 },
    ]);
  });

  it("reuses a freed lane", () => {
    // b1 branches off m2 and ends there; a1 later branches off m1.
    const rows = layoutCommits([c("b1", ["m2"]), c("m3", ["m2"]), c("m2", ["m1"]), c("a1", ["m1"]), c("m1", [])], ["m3"]);
    expect(rows.map((r) => r.col)).toEqual([1, 0, 0, 1, 0]);
  });

  it("gives every branch its own lane when reuse is off", () => {
    const rows = layoutCommits([c("b1", ["m2"]), c("m3", ["m2"]), c("m2", ["m1"]), c("a1", ["m1"]), c("m1", [])], ["m3"], {
      reuse: false,
    });
    expect(rows.map((r) => r.col)).toEqual([1, 0, 0, 2, 0]);
  });
});
