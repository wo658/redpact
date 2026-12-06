import { describe, expect, it } from "vitest";
import type { AgentItem, AgentRecord } from "../api/types";
import { elapsed, newestFirst, outputLines, runBadge, runHint, stopsBy } from "./runs";

const rec = (id: string, over: Partial<AgentRecord> = {}): AgentRecord => ({
  id,
  checkoutId: "c1",
  role: "merge",
  cli: "claude",
  signIn: "login",
  state: "exited",
  startedAt: "2026-12-03T09:00:00Z",
  endedAt: "2026-12-03T09:00:38Z",
  exitCode: 0,
  ...over,
});

describe("runBadge", () => {
  it.each([
    ["running", { label: "Running", tone: "run" }],
    ["exited", { label: "Exited", tone: "idle" }],
    ["failed", { label: "Failed", tone: "fail" }],
    ["cli_missing", { label: "CLI missing", tone: "warn" }],
    ["not_signed_in", { label: "Not signed in", tone: "warn" }],
  ] as const)("%s", (state, want) => {
    expect(runBadge(state)).toEqual(want);
  });
});

describe("runHint", () => {
  it.each([
    ["running says nothing", rec("1", { state: "running", endedAt: null, exitCode: null }), ""],
    ["exited says nothing", rec("1"), ""],
    ["a failure's exit code", rec("1", { state: "failed", exitCode: 2 }), "Exit code 2"],
    ["a failure without one was stopped", rec("1", { state: "failed", exitCode: null }), "Stopped or timed out"],
    ["the CLI is missing", rec("1", { state: "cli_missing", exitCode: null }), "claude is not on the runtime's PATH"],
    ["not signed in", rec("1", { state: "not_signed_in", exitCode: 1 }), "Sign in with claude, or store a setup token"],
  ])("%s", (_, r, want) => {
    expect(runHint(r)).toBe(want);
  });
});

describe("elapsed", () => {
  it.each([
    ["seconds", "2026-12-03T09:00:00Z", "2026-12-03T09:00:38Z", "38s"],
    ["minutes", "2026-12-03T09:00:00Z", "2026-12-03T09:04:10Z", "4m"],
    ["hours and minutes", "2026-12-03T09:00:00Z", "2026-12-03T10:05:00Z", "1h 5m"],
    ["never negative", "2026-12-03T09:00:00Z", "2026-12-03T08:59:00Z", "0s"],
  ])("%s", (_, from, to, want) => {
    expect(elapsed(from, to)).toBe(want);
  });
});

describe("stopsBy", () => {
  it("is the start plus the time limit", () => {
    expect(stopsBy(rec("1", { startedAt: "2026-12-03T20:56:00Z" }), 30)).toBe("2026-12-03T21:26:00.000Z");
  });
});

describe("newestFirst", () => {
  it("orders by start, then id", () => {
    const list = [
      rec("a", { startedAt: "2026-12-03T09:00:00Z" }),
      rec("c", { startedAt: "2026-12-03T10:00:00Z" }),
      rec("b", { startedAt: "2026-12-03T10:00:00Z" }),
    ];
    expect(newestFirst(list).map((r) => r.id)).toEqual(["c", "b", "a"]);
  });
});

describe("outputLines", () => {
  it("puts each item on its own lines, tools by name", () => {
    const items: AgentItem[] = [
      { kind: "text", text: "Merging feat/x into main\nconflict in a.kt" },
      { kind: "tool", tool: "Bash", text: "git show :2:a.kt" },
      { kind: "tool", tool: "Read" },
      { kind: "error", text: "Please run /login" },
      { kind: "note", text: "Stopped" },
    ];
    expect(outputLines(items)).toEqual([
      "Merging feat/x into main",
      "conflict in a.kt",
      "Bash git show :2:a.kt",
      "Read",
      "Error: Please run /login",
      "Stopped",
    ]);
  });
});
