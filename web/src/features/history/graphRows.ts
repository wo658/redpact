import type { DeliveryState, VerdictState, WorkItem } from "../../api/types";
import type { LaidOutRow } from "../../model/commitLayout";
import type { StateTone } from "../../model/inbox";

// The graph is drawn one row at a time: each row's SVG holds the lines into
// its node from above and the lines out of it to the row below, so a row's
// hover or selected background never covers another row's lines.
export const ROW = 32;
const MID = ROW / 2;
const LANE = 16;
const MIN_WIDTH = 88;

// laneX is a lane's centre in the row's graph column.
export const laneX = (lane: number) => 11 + lane * LANE;

// graphWidth fits the graph column to the widest row, never under the design's 88px.
export const graphWidth = (lanes: number) => Math.max(MIN_WIDTH, laneX(lanes - 1) + 13);

// Lane hues from kit.css: grey for the base branch in lane 0, then one hue per
// branch lane, repeating past the last.
const hues = ["ln-srch", "ln-ref", "ln-pay", "ln-cpn", "ln-usr", "ln-spr"];

export function laneClass(lane: number): string {
  return lane === 0 ? "ln-main" : hues[(lane - 1) % hues.length];
}

export interface Stroke {
  d: string;
  // The lane whose colour the line takes.
  lane: number;
}

// strokeLane names the branch a bending line belongs to. Lanes open and close
// to the right of the branch they leave, so the outer lane is the branch's:
// a branch folding into its parent keeps its colour, and a lane a merge opens
// takes the colour of the lane it opens.
function strokeLane(e: { from: number; to: number }): number {
  return Math.max(e.from, e.to);
}

// rowStrokes are a row's line paths: the upper half continues the lines the
// row above sent down, the lower half bends each line to its lane in the
// next row. Lines that would draw over each other are drawn once.
export function rowStrokes(prev: LaidOutRow | undefined, row: LaidOutRow): Stroke[] {
  const out: Stroke[] = [];
  const seen = new Set<string>();
  const add = (s: Stroke) => {
    if (!seen.has(s.d)) {
      seen.add(s.d);
      out.push(s);
    }
  };
  for (const e of prev?.edges ?? []) {
    add({ d: `M${laneX(e.to)} 0V${MID}`, lane: strokeLane(e) });
  }
  for (const e of row.edges) {
    const a = laneX(e.from);
    const b = laneX(e.to);
    const d = a === b ? `M${a} ${MID}V${ROW}` : `M${a} ${MID}C${a} ${ROW} ${b} ${MID} ${b} ${ROW}`;
    add({ d, lane: strokeLane(e) });
  }
  return out;
}

const verdictWords: Record<VerdictState, StateTone> = {
  ready: "info",
  blocked: "fail",
  stale: "warn",
  unverified: "caution",
};

const deliveryWords: Partial<Record<DeliveryState, { word: string; tone: StateTone }>> = {
  queued: { word: "queued", tone: "warn" },
  merging: { word: "merging", tone: "busy" },
  resolving: { word: "merging", tone: "busy" },
  merged: { word: "merged", tone: "pass" },
  conflict: { word: "conflict", tone: "fail" },
  failed: { word: "merge failed", tone: "fail" },
};

// branchWord is the one word a work branch's label carries in the graph: the
// merge's state while there is one, otherwise the branch's verdict. The
// History view shows no other verdict header.
export function branchWord(w: Pick<WorkItem, "delivery" | "verdict">): { word: string; tone: StateTone } {
  const merge = deliveryWords[w.delivery.state];
  if (merge) {
    return merge;
  }
  if (!w.verdict) {
    return { word: "not tested", tone: "draft" };
  }
  return { word: w.verdict.state, tone: verdictWords[w.verdict.state] };
}

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

// ago writes a time the short way a commit list does: 6m ago, 2h ago, 3d ago,
// and the date past a week.
export function ago(iso: string, now: number): string {
  const ms = now - Date.parse(iso);
  if (ms < MINUTE) {
    return "now";
  }
  if (ms < HOUR) {
    return `${Math.floor(ms / MINUTE)}m ago`;
  }
  if (ms < DAY) {
    return `${Math.floor(ms / HOUR)}h ago`;
  }
  if (ms < 7 * DAY) {
    return `${Math.floor(ms / DAY)}d ago`;
  }
  return new Date(iso).toLocaleDateString("en-US", { month: "short", day: "numeric", year: "numeric" });
}
