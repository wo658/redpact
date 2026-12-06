import { describe, expect, it } from "vitest";
import type { ReportState, TestRun, VerdictState, VersionDiff } from "../api/types";
import { defaultCases, deliveryTitle, diffLine, fixNote, fixTargets, headerKind, toolFile, type HeaderKind } from "./review";

describe("headerKind", () => {
  const cases: { name: string; state: ReportState | null; verdict: VerdictState | null; testing?: boolean; want: HeaderKind }[] = [
    { name: "a report that did not load", state: null, verdict: "ready", want: "none" },
    { name: "a report in review on ready code", state: "review", verdict: "ready", want: "ready" },
    { name: "a report in review whose tests are still running", state: "review", verdict: "ready", testing: true, want: "none" },
    { name: "a report in review on blocked code", state: "review", verdict: "blocked", want: "blocked" },
    { name: "blocked code without a summary", state: "draft", verdict: "blocked", want: "blocked" },
    { name: "tests that could not run", state: "draft", verdict: "unverified", want: "broken" },
    { name: "a report in review on stale code", state: "review", verdict: "stale", want: "ready" },
    { name: "a merge under way", state: "merging", verdict: "ready", want: "none" },
    { name: "a merged branch", state: "merged", verdict: "ready", want: "none" },
    { name: "an open pull request", state: "pr_open", verdict: "blocked", want: "none" },
    { name: "a merge that did not land", state: "merge_failed", verdict: "blocked", want: "merge_failed" },
    { name: "no summary yet on ready code", state: "draft", verdict: "ready", want: "none" },
    { name: "no run yet", state: "draft", verdict: null, want: "none" },
  ];
  for (const c of cases) {
    it(c.name, () => {
      expect(headerKind({ report: c.state ? { state: c.state } : null, verdict: c.verdict, testing: c.testing ?? false })).toBe(c.want);
    });
  }
});

describe("deliveryTitle", () => {
  it("names the version, the way of delivering and the target branch", () => {
    expect(deliveryTitle("merge", 1, "main")).toBe("Merge v1 into main");
    expect(deliveryTitle("merge", 2, "dev")).toBe("Merge v2 into dev");
    expect(deliveryTitle("pr", 1, "main")).toBe("Open a pull request for v1 into origin/main");
  });
});

const failed = (name: string, cases: TestRun["cases"]): TestRun => ({
  name,
  mode: "in-process",
  command: "go test",
  status: "finished",
  result: "failed",
  cases,
});

describe("fixTargets", () => {
  it("lists the failed tests that name their failed cases, each case by its index", () => {
    const run = {
      tests: [
        { ...failed("unit", undefined), result: "passed" as const },
        failed("api", [
          { suite: "PaymentClientTest", name: "capture", status: "failed", state: "new_failure" },
          { name: "slow", status: "failed", state: "broken_on_base" },
        ]),
        failed("lint", undefined),
      ],
    };
    expect(fixTargets(run)).toEqual([
      {
        test: "api",
        cases: [
          { index: 0, name: "PaymentClientTest > capture", isNew: true },
          { index: 1, name: "slow", isNew: false },
        ],
      },
    ]);
    expect(fixTargets(null)).toEqual([]);
  });

  it("picks the new failures first, or every case when none is new", () => {
    const mixed = {
      test: "api",
      cases: [
        { index: 0, name: "a", isNew: false },
        { index: 1, name: "b", isNew: true },
      ],
    };
    expect(defaultCases(mixed)).toEqual([1]);
    const old = {
      test: "api",
      cases: [
        { index: 0, name: "a", isNew: false },
        { index: 3, name: "b", isNew: false },
      ],
    };
    expect(defaultCases(old)).toEqual([0, 3]);
  });
});

describe("fixNote", () => {
  it("names the failing tests when no cases can be sent", () => {
    const run = { tests: [failed("api", undefined), { ...failed("unit", undefined), result: "runner_failed" as const }] };
    expect(fixNote(run)).toBe("These tests fail: api, unit. Fix them, run redpact test again and submit a new summary.");
    expect(fixNote({ tests: [] })).toBe("");
    expect(fixNote(null)).toBe("");
  });
});

describe("toolFile", () => {
  it("is the file a Read used, and nothing for a pattern or a command", () => {
    expect(toolFile({ kind: "tool", tool: "Read", text: "src/orders/RefundService.kt" })).toBe("src/orders/RefundService.kt");
    expect(toolFile({ kind: "tool", tool: "Grep", text: "refund" })).toBeNull();
    expect(toolFile({ kind: "tool", tool: "Read" })).toBeNull();
    expect(toolFile({ kind: "text", text: "src/a.kt" })).toBeNull();
  });
});

describe("diffLine", () => {
  const diff = (over: Partial<VersionDiff>): VersionDiff => ({
    reportId: "c1",
    version: 2,
    from: { version: 1, head: "a", base: "", submittedAt: "" },
    to: { version: 2, head: "b", base: "", submittedAt: "" },
    rewritten: false,
    commits: [],
    commitsTruncated: false,
    files: [],
    filesTruncated: false,
    totals: { changed: 0, insertions: 0, deletions: 0 },
    base: null,
    changeRequests: [],
    ...over,
  });
  const commit = { sha: "s", message: "m", author: "a", at: "", verdict: null };
  it("counts what changed since the version before", () => {
    expect(diffLine(diff({ commits: [commit, commit], totals: { changed: 3, insertions: 10, deletions: 2 } }))).toBe(
      "Since v1: 2 commits, 3 files changed (+10 −2)",
    );
    expect(diffLine(diff({ commits: [commit], totals: { changed: 1, insertions: 1, deletions: 0 }, rewritten: true }))).toBe(
      "Since v1: 1 commit, 1 file changed (+1 −0), history rewritten",
    );
    expect(diffLine(diff({}))).toBe("Since v1: no code changes");
  });
});
