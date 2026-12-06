import { describe, expect, it } from "vitest";
import { lineDiff } from "./diff";

describe("lineDiff", () => {
  it("returns no hunks for identical files", () => {
    expect(lineDiff(["a", "b"], ["a", "b"])).toEqual([]);
  });

  it("marks a whole new file as added", () => {
    expect(lineDiff(null, ["x", "y"])).toEqual([
      {
        oldStart: 0,
        newStart: 1,
        lines: [
          { kind: "add", text: "x", newNo: 1 },
          { kind: "add", text: "y", newNo: 2 },
        ],
      },
    ]);
  });

  it("keeps three lines of context around a change and numbers both sides", () => {
    const old = ["1", "2", "3", "4", "5", "6", "7", "8", "9"];
    const now = ["1", "2", "3", "4", "five", "6", "7", "8", "9"];
    expect(lineDiff(old, now)).toEqual([
      {
        oldStart: 2,
        newStart: 2,
        lines: [
          { kind: "ctx", text: "2", oldNo: 2, newNo: 2 },
          { kind: "ctx", text: "3", oldNo: 3, newNo: 3 },
          { kind: "ctx", text: "4", oldNo: 4, newNo: 4 },
          { kind: "del", text: "5", oldNo: 5 },
          { kind: "add", text: "five", newNo: 5 },
          { kind: "ctx", text: "6", oldNo: 6, newNo: 6 },
          { kind: "ctx", text: "7", oldNo: 7, newNo: 7 },
          { kind: "ctx", text: "8", oldNo: 8, newNo: 8 },
        ],
      },
    ]);
  });

  it("splits changes that are far apart into separate hunks", () => {
    const old = Array.from({ length: 20 }, (_, i) => `l${i + 1}`);
    const now = [...old];
    now[1] = "changed2";
    now[17] = "changed18";
    const hunks = lineDiff(old, now);
    expect(hunks.length).toBe(2);
    expect(hunks.map((h) => [h.oldStart, h.newStart])).toEqual([
      [1, 1],
      [15, 15],
    ]);
  });
});
