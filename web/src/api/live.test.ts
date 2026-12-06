import { describe, expect, it, vi } from "vitest";
import { wholeDelivery } from "./client";
import { applyEvent, gathered } from "./live";
import type { AgentRecord, RuntimeEvent } from "./types";

// The cache keys screens hold, as api/queries.ts names them.
const keys = [
  ["projects"],
  ["health"],
  ["stack", "p1"],
  ["diagram", "p1"],
  ["diagram", "p2"],
  ["repo-graph", "repo1"],
  ["work"],
  ["inbox", "p1"],
  ["checkout", "c1"],
  ["checkout", "c2"],
  ["run", "r1"],
  ["run", "r2"],
  ["run-log", "r1", "unit"],
  ["run-log", "r2", "unit"],
  ["report", "c1"],
  ["report", "c2"],
  ["changes", "c1"],
  ["changes", "c2"],
  ["commit-changes", "repo1", "abc"],
  ["tree", "repo1", "abc"],
  ["agents", "c1"],
  ["agents", "c2"],
  ["agent-output", "a1"],
  ["agent-output", "a2"],
  ["project-agents", "c1", "c2"],
];

const at = "2026-12-03T00:00:00Z";
const agentRecord: AgentRecord = {
  id: "a1",
  checkoutId: "c1",
  role: "ask",
  cli: "claude",
  signIn: "login",
  state: "running",
  startedAt: at,
  endedAt: null,
  exitCode: null,
};
const ids = { at, runId: "r1", checkoutId: "c1" };

// refreshed lists the keys an event asks to fetch again, and the log text it
// appends.
function refreshed(e: RuntimeEvent) {
  const again: string[] = [];
  const appended: { key: string; text: string }[] = [];
  applyEvent(e, (match, update) => {
    for (const k of keys) {
      if (!match(k)) {
        continue;
      }
      if (update) {
        appended.push({ key: k.join(" "), text: update("old ") as string });
      } else {
        again.push(k.join(" "));
      }
    }
  });
  return { again, appended };
}

describe("applyEvent", () => {
  const cases: { name: string; e: RuntimeEvent; again: string[] }[] = [
    { name: "run.queued", e: { type: "run.queued", ...ids }, again: ["work", "inbox p1", "checkout c1", "run r1"] },
    { name: "run.started", e: { type: "run.started", ...ids }, again: ["work", "inbox p1", "checkout c1", "run r1"] },
    { name: "test.started", e: { type: "test.started", ...ids, test: "unit", command: "go test" }, again: ["run r1"] },
    {
      name: "test.finished",
      e: { type: "test.finished", ...ids, test: "unit", result: "passed" },
      again: ["run r1"],
    },
    {
      name: "run.finished",
      e: { type: "run.finished", ...ids, result: "passed", verdict: { state: "ready", reasons: [] } },
      // The report's facts follow the last finished run.
      again: ["work", "inbox p1", "checkout c1", "run r1", "run-log r1 unit", "report c1"],
    },
    {
      name: "report.updated",
      e: { type: "report.updated", at, reportId: "rep1", checkoutId: "c1" },
      again: ["work", "inbox p1", "checkout c1", "report c1"],
    },
    {
      name: "merge.state",
      e: { type: "merge.state", at, checkoutId: "c1", state: "merged", delivery: wholeDelivery({ state: "merged", into: "main" }) },
      // A merge moves the target branch, so the graph is asked for again
      // too, and the merges behind it in the queue move up.
      again: ["repo-graph repo1", "work", "inbox p1", "checkout c1", "checkout c2", "report c1"],
    },
    {
      name: "checkout.changed for one checkout",
      e: { type: "checkout.changed", at, checkoutId: "c1" },
      // A commit there adds to the graph and moves where it stands.
      again: ["repo-graph repo1", "work", "inbox p1", "checkout c1", "report c1", "changes c1"],
    },
    {
      name: "checkout.changed for a whole repository",
      e: { type: "checkout.changed", at },
      // A branch every worktree shares moved, or worktrees came or went.
      again: ["repo-graph repo1", "work", "inbox p1", "checkout c1", "checkout c2", "report c1", "report c2", "changes c1", "changes c2"],
    },
    {
      name: "diagram.updated",
      e: { type: "diagram.updated", at, projectId: "p1" },
      again: ["diagram p1"],
    },
    {
      name: "agent.started",
      e: { type: "agent.started", at, agentId: "a1", checkoutId: "c1", agent: agentRecord },
      again: ["inbox p1", "agents c1", "project-agents c1 c2"],
    },
    {
      name: "agent.finished",
      e: { type: "agent.finished", at, agentId: "a1", checkoutId: "c1", agent: agentRecord },
      // The output is fetched whole once it is complete.
      again: ["inbox p1", "agents c1", "agent-output a1", "project-agents c1 c2"],
    },
  ];
  for (const tc of cases) {
    it(`${tc.name} fetches only what it changed`, () => {
      const got = refreshed(tc.e);
      expect(got.again).toEqual(tc.again);
      expect(got.appended).toEqual([]);
    });
  }

  it("agent.output adds items to that agent's open output and fetches nothing", () => {
    const added: unknown[] = [];
    applyEvent({ type: "agent.output", at, agentId: "a1", checkoutId: "c1", items: [{ kind: "text", text: "Hi." }] }, (match, update) => {
      expect(keys.filter(match)).toEqual([["agent-output", "a1"]]);
      added.push(update!([{ kind: "note", text: "before" }]), update!(undefined));
    });
    expect(added).toEqual([
      [
        { kind: "note", text: "before" },
        { kind: "text", text: "Hi." },
      ],
      undefined,
    ]);
  });

  it("test.log appends to that test's open log and fetches nothing", () => {
    const got = refreshed({ type: "test.log", ...ids, test: "unit", text: "line 1\nline 2\n" });
    expect(got.again).toEqual([]);
    expect(got.appended).toEqual([{ key: "run-log r1 unit", text: "old line 1\nline 2\n" }]);
  });
});

// A merge sends a dozen events within a second. Each refresh drops the
// answer of the one before it, so they are gathered and asked for once.
describe("gathered", () => {
  const run = (type: "run.queued" | "run.started", checkoutId: string): RuntimeEvent => ({ type, at, runId: "r1", checkoutId });

  it("refreshes each key once after a burst of events", () => {
    vi.useFakeTimers();
    const asked: string[] = [];
    const g = gathered(
      (match) => {
        asked.push(...keys.filter(match).map((k) => k.join(" ")));
      },
      100,
      1000,
    );
    g(run("run.queued", "c1"));
    g(run("run.started", "c1"));
    g(run("run.queued", "c2"));
    expect(asked).toEqual([]);
    vi.advanceTimersByTime(100);
    expect(asked.toSorted()).toEqual(["checkout c1", "checkout c2", "inbox p1", "run r1", "work"]);
    vi.useRealTimers();
  });

  it("does not wait longer than the limit while events keep coming", () => {
    vi.useFakeTimers();
    let asks = 0;
    const g = gathered(
      () => {
        asks++;
      },
      100,
      300,
    );
    for (let t = 0; t < 500; t += 50) {
      g(run("run.queued", "c1"));
      vi.advanceTimersByTime(50);
    }
    expect(asks).toBeGreaterThan(0);
    vi.useRealTimers();
  });

  it("adds log lines at once", () => {
    const texts: string[] = [];
    const g = gathered(
      (_, update) => {
        if (update) {
          texts.push(update("a") as string);
        }
      },
      100,
      1000,
    );
    g({ type: "test.log", at, runId: "r1", checkoutId: "c1", test: "unit", text: "b" });
    expect(texts.length).toBeGreaterThan(0);
  });
});

describe("gathered, while a refresh is under way", () => {
  it("waits for it to end and then refreshes once more", async () => {
    vi.useFakeTimers();
    const ends: (() => void)[] = [];
    let asks = 0;
    const g = gathered(
      () => {
        asks++;
        return new Promise<void>((end) => ends.push(end));
      },
      100,
      1000,
    );
    const e: RuntimeEvent = { type: "test.started", at, runId: "r1", checkoutId: "c1", test: "unit", command: "go test" };
    g(e);
    vi.advanceTimersByTime(100);
    expect(asks).toBe(1);
    // Two more events while the first answer is on its way: asking again now
    // would drop that answer.
    g(e);
    vi.advanceTimersByTime(100);
    g(e);
    vi.advanceTimersByTime(100);
    expect(asks).toBe(1);
    ends[0]();
    await vi.advanceTimersByTimeAsync(0);
    expect(asks).toBe(2);
    ends[1]();
    await vi.advanceTimersByTimeAsync(0);
    expect(asks).toBe(2);
    vi.useRealTimers();
  });
});
