import { expect, it } from "vitest";
import type { View } from "@/api/generated/report";
import { mergeBlocker } from "./delivery-status";

const review = { state: "review", summary: { stale: false }, facts: {} } as unknown as View;

// Asking to merge is the decision: the merge manager merges, then runs the
// tests on the merged code, so the last verdict never blocks the button.
it.each([
  { name: "a ready verdict", view: review, verdict: "ready", want: "" },
  { name: "a stale verdict", view: review, verdict: "stale", want: "" },
  { name: "a blocked verdict", view: review, verdict: "blocked", want: "" },
  { name: "no verdict", view: review, verdict: undefined, want: "" },
  { name: "no report", view: { state: "draft" } as unknown as View, verdict: undefined, want: "" },
  {
    name: "an out-of-date report",
    view: { ...review, summary: { stale: true } } as unknown as View,
    verdict: "ready",
    want: "The report is out of date.",
  },
  { name: "changes requested", view: { ...review, state: "draft" } as View, verdict: "ready", want: "Waiting for an updated report." },
] as const)("merge with $name", ({ view, verdict, want }) => {
  const shown = { ...view, facts: { verdict: verdict && { state: verdict } } } as View;
  expect(mergeBlocker(view && shown, "main", "feat/x", false)).toBe(want);
});

it("waits for a running test and needs a target", () => {
  expect(mergeBlocker(review, "main", "feat/x", true)).toBe("Waiting for test results.");
  expect(mergeBlocker(review, "main", "main", false)).toBe("No merge target available.");
});

it("needs commits to merge work without a report", () => {
  const unreported = (ahead: number) => ({ state: "draft", facts: { ahead } }) as unknown as View;
  expect(mergeBlocker(unreported(0), "main", "feat/x", false)).toBe("No commits to merge.");
  expect(mergeBlocker(unreported(2), "main", "feat/x", false)).toBe("");
});
