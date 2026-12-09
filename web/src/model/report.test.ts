import { describe, expect, it } from "vitest";
import type { ChangeRequest, ReportState } from "../api/types";
import { changeRequestBody, fileStats, refusalText, reportActions, reportStateLabels, reportStateTones, splitRequests } from "./report";

const states: ReportState[] = ["draft", "review", "merging", "merged", "merge_failed"];
const summary = { text: "Adds refunds.", format: "text" as const, at: "2026-12-01T10:00:00Z", stale: false };

describe("report state", () => {
  it("has a label and a tone for every state", () => {
    for (const s of states) {
      expect(reportStateLabels[s]).toBeTruthy();
      expect(reportStateTones[s]).toBeTruthy();
    }
    expect(reportStateLabels.review).toBe("In review");
    expect(reportStateTones.merge_failed).toBe("bad");
    // The merge manager's states, as the chips and dots in the lists read.
    expect([reportStateLabels.merging, reportStateLabels.merged, reportStateLabels.merge_failed]).toEqual([
      "Merging",
      "Merged",
      "Merge failed",
    ]);
    expect([reportStateTones.merging, reportStateTones.merged]).toEqual(["info", "ok"]);
  });
});

describe("reportActions", () => {
  const cases: { state: ReportState; withSummary: boolean; merge: boolean; requestChanges: boolean }[] = [
    { state: "draft", withSummary: false, merge: false, requestChanges: false },
    { state: "draft", withSummary: true, merge: false, requestChanges: true },
    { state: "review", withSummary: true, merge: true, requestChanges: true },
    { state: "merging", withSummary: true, merge: false, requestChanges: false },
    { state: "merged", withSummary: true, merge: false, requestChanges: false },
    { state: "merge_failed", withSummary: true, merge: false, requestChanges: true },
  ];
  for (const tc of cases) {
    it(`${tc.state}${tc.withSummary ? "" : " without a summary"}: merge ${tc.merge}, request changes ${tc.requestChanges}`, () => {
      expect(reportActions({ state: tc.state, summary: tc.withSummary ? summary : null })).toEqual({
        merge: tc.merge,
        requestChanges: tc.requestChanges,
      });
    });
  }
});

describe("changeRequestBody", () => {
  it("trims the text and sends nothing when it is empty", () => {
    expect(changeRequestBody("  Add a test.\n")).toBe("Add a test.");
    expect(changeRequestBody("")).toBeNull();
    expect(changeRequestBody(" \n\t ")).toBeNull();
  });
});

describe("refusalText", () => {
  it("puts the runtime's refusals in plain words", () => {
    expect(refusalText("invalid_request")).toMatch(/empty/);
    expect(refusalText("not_found")).toMatch(/no longer/);
  });

  it("keeps a code it does not know visible", () => {
    expect(refusalText("http_500")).toBe("The runtime refused: http_500");
  });
});

describe("splitRequests", () => {
  it("lists open requests and closed ones apart, newest first", () => {
    const r = (id: number, open: boolean): ChangeRequest => ({
      id,
      body: `r${id}`,
      at: "2026-12-01T10:00:00Z",
      open,
      version: 1,
      answeredBy: open ? null : 2,
    });
    const got = splitRequests([r(1, false), r(2, false), r(3, true)]);
    expect(got.open.map((x) => x.id)).toEqual([3]);
    expect(got.closed.map((x) => x.id)).toEqual([2, 1]);
  });
});

describe("fileStats", () => {
  it("counts files in words", () => {
    expect(fileStats({ changed: 3, insertions: 10, deletions: 2 })).toBe("3 files changed");
    expect(fileStats({ changed: 1, insertions: 1, deletions: 0 })).toBe("1 file changed");
    expect(fileStats({ changed: 0, insertions: 0, deletions: 0 })).toBe("No files changed");
  });
});
