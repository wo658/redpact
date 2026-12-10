import { describe, expect, it } from "vitest";
import type { Run, TestCase, TestRun } from "../api/types";
import { ago, excerpt, failureCards, testBadge } from "./testRun";

const NOW = Date.parse("2026-12-01T12:00:00Z");
const at = (min: number) => new Date(NOW - min * 60_000).toISOString();

const mk = (over: Partial<TestRun>): TestRun => ({
  name: "unit",
  mode: "in-process",
  command: "./gradlew test",
  status: "finished",
  result: "passed",
  exitCode: 0,
  state: "healthy",
  ...over,
});

const failed = (over: Partial<TestRun>) => mk({ result: "failed", exitCode: 1, state: "new_failure", ...over });

const kase = (suite: string, name: string, over: Partial<TestCase> = {}): TestCase => ({ suite, name, status: "failed", ...over });

const run = (tests: TestRun[], over: Partial<Run> = {}): Run => ({
  id: "20261201-113000-ab12",
  checkoutId: "co-1",
  worktree: "/w",
  status: "finished",
  result: tests.every((t) => t.result === "passed") ? "passed" : "failed",
  verdict: { state: "ready", reasons: [] },
  startedAt: at(33),
  finishedAt: at(30),
  source: { start: { commit: "23ce7d9a1b2c3d4e", changes: "" } },
  base: { branch: "main", commit: "f00" },
  tests,
  ...over,
});

describe("ago", () => {
  it.each([
    [0.2, "just now"],
    [1, "1m ago"],
    [30, "30m ago"],
    [60, "1h ago"],
    [60 * 47, "47h ago"],
    [60 * 48, "2d ago"],
  ])("%s minutes", (min, want) => {
    expect(ago(at(min), NOW)).toBe(want);
  });
});

describe("failureCards", () => {
  it.each<[string, TestRun[], { name: string; group: string; test: string; caseIndex?: number }[]]>([
    ["no failures", [mk({})], []],
    ["a failure the base shares is not new", [failed({ state: "broken_on_base" })], []],
    [
      "a new failure without cases is the test itself",
      [failed({ name: "api", command: "./gradlew apiTest" })],
      [{ name: "api", group: "./gradlew apiTest", test: "api" }],
    ],
    [
      "compared cases: only the new ones, by their index",
      [
        failed({
          name: "api",
          cases: [kase("A", "old", { state: "broken_on_base" }), kase("B", "new", { state: "new_failure" })],
        }),
      ],
      [{ name: "new", group: "B", test: "api", caseIndex: 1 }],
    ],
    [
      "uncompared cases of a new failure: every failed case",
      [failed({ name: "api", cases: [kase("A", "one"), kase("", "two")] })],
      [
        { name: "one", group: "A", test: "api", caseIndex: 0 },
        { name: "two", group: "api", test: "api", caseIndex: 1 },
      ],
    ],
  ])("%s", (_, tests, want) => {
    expect(
      failureCards(run(tests)).map(({ name, group, test, caseIndex }) => ({
        name,
        group,
        test,
        ...(caseIndex !== undefined ? { caseIndex } : {}),
      })),
    ).toEqual(want);
  });
});

describe("testBadge", () => {
  it.each<[string, Partial<TestRun>, { label: string; tone: string }]>([
    ["passed", {}, { label: "Passed", tone: "pass" }],
    ["new failure", { result: "failed", state: "new_failure" }, { label: "New failure", tone: "fail" }],
    ["fails on base", { result: "failed", state: "broken_on_base" }, { label: "Fails on main too", tone: "warn" }],
    ["flaky", { result: "failed", state: "flaky" }, { label: "Flaky", tone: "warn" }],
    ["uncompared", { result: "failed", state: "not_compared", exitCode: 2 }, { label: "Exit 2", tone: "warn" }],
    ["did not finish", { result: "runner_failed" }, { label: "Did not finish", tone: "warn" }],
    ["running", { status: "running", result: undefined }, { label: "Running", tone: "run" }],
    ["queued", { status: "queued", result: undefined }, { label: "Queued", tone: "idle" }],
    ["canceled", { status: "canceled", result: undefined }, { label: "Canceled", tone: "idle" }],
  ])("%s", (_, over, want) => {
    expect(testBadge(mk(over), "main")).toEqual(want);
  });
});

describe("excerpt", () => {
  const log = [
    "> Task :apiTest",
    "a",
    "b",
    "[redpact] failed case 1 of 1: A > one",
    "expected 200",
    "but was 502",
    "  at X",
    "BUILD FAILED",
  ];
  it.each<[string, Parameters<typeof excerpt>[1], ReturnType<typeof excerpt>]>([
    [
      "a case's lines, its message marked",
      { log: { from: 4, to: 7 }, message: "expected 200\nbut was 502" },
      { first: 4, lines: log.slice(3, 7), marked: { from: 5, to: 6 } },
    ],
    ["a case whose message is not in its lines", { log: { from: 4, to: 7 }, message: "other" }, { first: 4, lines: log.slice(3, 7) }],
    ["no case: the end of the log", {}, { first: 1, lines: log }],
  ])("%s", (_, c, want) => {
    expect(excerpt(log, c)).toEqual(want);
  });

  it("keeps at most the last lines without a case, and the first of a case", () => {
    const long = Array.from({ length: 40 }, (_, i) => `l${i + 1}`);
    expect(excerpt(long, {}).first).toBe(29);
    expect(excerpt(long, {}).lines).toHaveLength(12);
    const c = excerpt(long, { log: { from: 2, to: 40 }, message: "l3" });
    expect([c.first, c.lines.length, c.marked]).toEqual([2, 12, { from: 3, to: 3 }]);
  });
});
