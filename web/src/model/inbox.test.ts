import { describe, expect, it } from "vitest";
import type { InboxGroup, InboxReason } from "../api/types";
import { workGroups, workState } from "./inbox";

describe("workState", () => {
  const row = (group: InboxGroup, ...reasons: InboxReason[]) => ({ checkoutId: "co-1", group, reasons });
  it.each([
    ["a report to review", row("needs_you", { kind: "review" }), { label: "Ready", tone: "info", note: "", tab: "report" }],
    [
      "new failures",
      row("blocked", { kind: "new_failures", count: 2 }, { kind: "uncommitted" }),
      { label: "Blocked", tone: "fail", note: "", tab: "tests" },
    ],
    ["a conflict", row("blocked", { kind: "conflict" }), { label: "Blocked", tone: "fail", note: "", tab: "tests" }],
    // An unverified verdict is blocked too, but proves nothing either way.
    ["a test that did not finish", row("blocked", { kind: "not_run" }), { label: "Unverified", tone: "caution", note: "", tab: "tests" }],
    [
      "code that changed during the run",
      row("blocked", { kind: "source_changed" }, { kind: "not_compared" }),
      { label: "Unverified", tone: "caution", note: "", tab: "tests" },
    ],
    ["flaky failures", row("blocked", { kind: "flaky", count: 1 }), { label: "Unverified", tone: "caution", note: "", tab: "tests" }],
    ["a partial run", row("blocked", { kind: "partial" }), { label: "Unverified", tone: "caution", note: "", tab: "tests" }],
    ["a failed merge", row("blocked", { kind: "delivery_failed" }), { label: "Merge failed", tone: "fail", note: "", tab: "report" }],
    ["a run", row("in_progress", { kind: "running" }), { label: "Running", tone: "busy", note: "", tab: "tests" }],
    ["a queued run", row("in_progress", { kind: "queued", count: 2 }), { label: "Queued", tone: "warn", note: "queued", tab: "tests" }],
    ["a merge", row("in_progress", { kind: "delivering" }), { label: "Merging", tone: "busy", note: "Merging", tab: "report" }],
    ["an agent at work", row("in_progress", { kind: "agent_active" }), { label: "Working", tone: "warn", note: "", tab: "report" }],
    ["no report", row("in_progress", { kind: "no_report" }), { label: "No report", tone: "draft", note: "", tab: "tests" }],
    ["untested work", row("idle", { kind: "not_tested" }), { label: "Not tested", tone: "draft", note: "", tab: "tests" }],
    [
      "open change requests",
      row("in_progress", { kind: "changes_requested", count: 1 }),
      { label: "Sent back", tone: "warn", note: "", tab: "report" },
    ],
    ["a stale verdict", row("in_progress", { kind: "base_moved", count: 2 }), { label: "Stale", tone: "warn", note: "", tab: "tests" }],
    ["merged work", row("done", { kind: "merged" }), { label: "Merged", tone: "pass", note: "", tab: "report" }],
    ["an open pull request", row("done", { kind: "pr_open" }), { label: "PR open", tone: "pass", note: "", tab: "report" }],
    // Commits Redpact never tested or heard a report on: its changes are all there is to read.
    [
      "work nobody submitted",
      row("unsubmitted", { kind: "unsubmitted", count: 3 }),
      { label: "Not submitted", tone: "draft", note: "", tab: "changes" },
    ],
    ["a row without reasons", row("idle"), { label: "Not tested", tone: "draft", note: "", tab: "tests" }],
  ])("reads %s", (_, r, want) => {
    expect(workState(r)).toEqual(want);
  });
});

describe("workGroups", () => {
  it("keeps the sidebar's groups, in order, with work nobody submitted last, and drops empty ones", () => {
    const rows = [
      { checkoutId: "e", group: "unsubmitted" as const },
      { checkoutId: "a", group: "in_progress" as const },
      { checkoutId: "b", group: "needs_you" as const },
      { checkoutId: "c", group: "done" as const },
      { checkoutId: "f", group: "idle" as const },
      { checkoutId: "d", group: "needs_you" as const },
    ];
    expect(workGroups(rows).map((g) => [g.title, g.rows.map((r) => r.checkoutId)])).toEqual([
      ["Needs you", ["b", "d"]],
      ["In progress", ["a"]],
      ["Not submitted", ["e"]],
    ]);
  });
});
