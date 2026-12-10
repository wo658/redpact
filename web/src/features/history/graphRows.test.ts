import { describe, expect, it } from "vitest";
import type { Delivery, Verdict, WorkItem } from "../../api/types";
import type { LaidOutRow } from "../../model/commitLayout";
import { ago, branchWord, graphWidth, laneClass, laneX, rowStrokes } from "./graphRows";

describe("laneClass", () => {
  const cases: { lane: number; want: string }[] = [
    { lane: 0, want: "ln-main" },
    { lane: 1, want: "ln-srch" },
    { lane: 2, want: "ln-ref" },
    { lane: 6, want: "ln-spr" },
    // Past the palette, the branch hues repeat; grey stays the base's.
    { lane: 7, want: "ln-srch" },
    { lane: 8, want: "ln-ref" },
  ];
  for (const c of cases) {
    it(`colours lane ${c.lane} ${c.want}`, () => {
      expect(laneClass(c.lane)).toBe(c.want);
    });
  }
});

describe("graphWidth", () => {
  const cases: { lanes: number; want: number }[] = [
    { lanes: 1, want: 88 },
    { lanes: 5, want: 88 },
    { lanes: 8, want: laneX(7) + 13 },
  ];
  for (const c of cases) {
    it(`fits ${c.lanes} lanes`, () => {
      expect(graphWidth(c.lanes)).toBe(c.want);
    });
  }
});

const row = (col: number, edges: [number, number][]): LaidOutRow => ({
  sha: "x",
  col,
  edges: edges.map(([from, to]) => ({ from, to })),
  lanes: 3,
});

describe("rowStrokes", () => {
  const x = laneX;
  const cases: { name: string; prev?: LaidOutRow; row: LaidOutRow; want: { d: string; lane: number }[] }[] = [
    { name: "draws nothing for a lone commit", row: row(0, []), want: [] },
    {
      name: "runs a straight lane down from the node",
      row: row(0, [[0, 0]]),
      want: [{ d: `M${x(0)} 16V32`, lane: 0 }],
    },
    {
      name: "comes in from above where the row above went",
      prev: row(0, [[0, 0]]),
      row: row(0, []),
      want: [{ d: `M${x(0)} 0V16`, lane: 0 }],
    },
    {
      name: "colours a lane folding into its parent by the branch it leaves",
      row: row(2, [[2, 0]]),
      want: [{ d: `M${x(2)} 16C${x(2)} 32 ${x(0)} 16 ${x(0)} 32`, lane: 2 }],
    },
    {
      name: "colours a lane a merge opens by the branch it opens",
      row: row(0, [
        [0, 0],
        [0, 1],
      ]),
      want: [
        { d: `M${x(0)} 16V32`, lane: 0 },
        { d: `M${x(0)} 16C${x(0)} 32 ${x(1)} 16 ${x(1)} 32`, lane: 1 },
      ],
    },
    {
      name: "draws two lanes that meet the same way once",
      prev: row(1, [
        [0, 0],
        [0, 0],
      ]),
      row: row(0, []),
      want: [{ d: `M${x(0)} 0V16`, lane: 0 }],
    },
    {
      name: "keeps a folded lane's colour on the row below",
      prev: row(2, [[2, 0]]),
      row: row(0, []),
      want: [{ d: `M${x(0)} 0V16`, lane: 2 }],
    },
  ];
  for (const c of cases) {
    it(c.name, () => {
      expect(rowStrokes(c.prev, c.row)).toEqual(c.want);
    });
  }
});

const delivery = (state: Delivery["state"]) => ({ state }) as Delivery;
const verdict = (state: Verdict["state"]) => ({ state }) as Verdict;
const work = (d: Delivery["state"], v: Verdict["state"] | null) => ({ delivery: delivery(d), verdict: v ? verdict(v) : null }) as WorkItem;

describe("branchWord", () => {
  const cases: { name: string; w: WorkItem; want: ReturnType<typeof branchWord> }[] = [
    { name: "shows a ready verdict", w: work("none", "ready"), want: { word: "ready", tone: "info" } },
    { name: "shows a blocked verdict", w: work("none", "blocked"), want: { word: "blocked", tone: "fail" } },
    { name: "shows a stale verdict", w: work("none", "stale"), want: { word: "stale", tone: "warn" } },
    { name: "shows an unverified verdict", w: work("none", "unverified"), want: { word: "unverified", tone: "caution" } },
    { name: "says not tested before the first verdict", w: work("none", null), want: { word: "not tested", tone: "draft" } },
    { name: "says merging while the merge runs", w: work("merging", "ready"), want: { word: "merging", tone: "busy" } },
    { name: "says merging while an agent resolves", w: work("resolving", "ready"), want: { word: "merging", tone: "busy" } },
    { name: "says queued in the merge queue", w: work("queued", "ready"), want: { word: "queued", tone: "warn" } },
    { name: "says merged once landed", w: work("merged", "ready"), want: { word: "merged", tone: "pass" } },
    { name: "says conflict on a conflict", w: work("conflict", "ready"), want: { word: "conflict", tone: "fail" } },
  ];
  for (const c of cases) {
    it(c.name, () => {
      expect(branchWord(c.w)).toEqual(c.want);
    });
  }
});

describe("ago", () => {
  const now = Date.parse("2026-12-04T12:00:00Z");
  const cases: { at: string; want: string }[] = [
    { at: "2026-12-04T11:59:40Z", want: "now" },
    { at: "2026-12-04T11:54:00Z", want: "6m ago" },
    { at: "2026-12-04T11:00:30Z", want: "59m ago" },
    { at: "2026-12-04T10:30:00Z", want: "1h ago" },
    { at: "2026-12-03T13:00:00Z", want: "23h ago" },
    { at: "2026-12-01T12:00:00Z", want: "3d ago" },
    { at: "2026-10-01T12:00:00Z", want: "Oct 1, 2026" },
    // A clock a little ahead of this one is still now.
    { at: "2026-12-04T12:00:20Z", want: "now" },
  ];
  for (const c of cases) {
    it(`writes ${c.at} as ${c.want}`, () => {
      expect(ago(c.at, now)).toBe(c.want);
    });
  }
});
