import { describe, expect, it } from "vitest";
import type { Delivery, DeliveryReason, DeliveryState, RepoGraph, ReportState } from "../api/types";
import {
  deliveryHeadline,
  deliveryInProgress,
  deliveryReasonText,
  deliveryRefusalIsPause,
  deliveryRefusalText,
  deliveryTones,
  mergeGate,
  mergeTargets,
  standingDelivery,
} from "./delivery";

const none: Delivery = {
  state: "none",
  how: "",
  into: "",
  head: "",
  commit: "",
  runId: "",
  reason: "",
  detail: "",
  conflicts: [],
  agentId: "",
  url: "",
  at: "",
};
const delivery = (d: Partial<Delivery>): Delivery => ({ ...none, how: "merge", into: "main", ...d });

describe("mergeGate", () => {
  const cases: { report: ReportState | null; allowed: boolean; why: RegExp }[] = [
    { report: null, allowed: false, why: /no work report/i },
    { report: "draft", allowed: false, why: /change request is open/ },
    // Asking to merge is the decision on the report.
    { report: "review", allowed: true, why: /^$/ },
    { report: "merging", allowed: false, why: /already under way/ },
    { report: "merged", allowed: false, why: /already merged/i },
    // The failure stands for this code, so it may be tried again.
    { report: "merge_failed", allowed: true, why: /^$/ },
  ];
  for (const tc of cases) {
    it(`${tc.report ?? "no report"}: merge ${tc.allowed ? "allowed" : "not allowed"}`, () => {
      const got = mergeGate(tc.report);
      expect(got.allowed).toBe(tc.allowed);
      expect(got.why).toMatch(tc.why);
    });
  }
});

describe("deliveryReasonText", () => {
  const cases: { reason: DeliveryReason; want: RegExp }[] = [
    { reason: "stale", want: /code or the summary changed, or changes were requested/ },
    { reason: "uncommitted", want: /not committed/ },
    { reason: "conflict", want: /conflicts with main/ },
    { reason: "tests_failed", want: /merged code fails tests that pass on main/ },
    { reason: "target_moved", want: /main kept moving/ },
    { reason: "target_dirty", want: /main is checked out .* uncommitted changes/ },
    { reason: "agent_failed", want: /merge agent did not finish/ },
    { reason: "agent_overreach", want: /files that did not conflict/ },
    { reason: "canceled", want: /Redpact stopped/ },
    { reason: "base_not_merged", want: /does not hold origin\/main/ },
  ];
  for (const tc of cases) {
    it(`says ${tc.reason} in plain words`, () => {
      expect(deliveryReasonText(delivery({ state: "failed", reason: tc.reason }))).toMatch(tc.want);
    });
  }

  it("keeps a reason it does not know visible, and says nothing without one", () => {
    expect(deliveryReasonText(delivery({ state: "failed", reason: "disk_full" as DeliveryReason }))).toContain("disk_full");
    expect(deliveryReasonText(delivery({ state: "merged" }))).toBe("");
  });
});

describe("deliveryRefusalText", () => {
  it("puts the runtime's refusals in plain words", () => {
    expect(deliveryRefusalText("not_reviewable")).toMatch(/not waiting for review/);
    expect(deliveryRefusalText("version_mismatch")).toMatch(/newer summary/);
    expect(deliveryRefusalText("already_delivering")).toMatch(/already/);
    expect(deliveryRefusalText("no_conflict")).toMatch(/nothing for the merge agent to fix/i);
    expect(deliveryRefusalText("agent_running")).toMatch(/agent is already running/);
    expect(deliveryRefusalText("not_supported")).toMatch(/cannot do this yet/);
    expect(deliveryRefusalText("invalid_request")).toMatch(/other than the worktree's own/);
    expect(deliveryRefusalText("pr_unavailable")).toMatch(/origin on GitHub/);
    expect(deliveryRefusalText("remote_changed")).toMatch(/origin changed/);
    expect(deliveryRefusalText("not_found")).toMatch(/no longer known/);
    expect(deliveryRefusalText("shutting_down")).toMatch(/restarting/);
  });

  it("tells a pause from a refusal: a restarting runtime takes the merge once it is back", () => {
    expect(deliveryRefusalIsPause("shutting_down")).toBe(true);
    expect(deliveryRefusalIsPause("version_mismatch")).toBe(false);
    expect(deliveryRefusalIsPause("http_500")).toBe(false);
  });

  it("keeps a code it does not know visible", () => {
    expect(deliveryRefusalText("http_500")).toContain("http_500");
  });
});

describe("delivery state", () => {
  const states: DeliveryState[] = ["none", "queued", "merging", "resolving", "merged", "conflict", "failed"];

  it("has a tone for every state and says which are in progress", () => {
    for (const s of states) {
      expect(deliveryTones[s]).toBeTruthy();
    }
    expect(deliveryTones.merged).toBe("ok");
    expect(deliveryTones.conflict).toBe("bad");
    expect(deliveryTones.failed).toBe("bad");
    expect(states.filter(deliveryInProgress)).toEqual(["queued", "merging", "resolving"]);
  });

  const headlines: { d: Partial<Delivery>; want: string }[] = [
    { d: { state: "queued" }, want: "Waiting for its turn to merge into main" },
    { d: { state: "queued", position: 2 }, want: "Waiting for its turn to merge into main, 2nd in line" },
    { d: { state: "merging" }, want: "Merging feature into main and running the tests" },
    { d: { state: "resolving" }, want: "The merge agent is fixing the merge" },
    { d: { state: "merged", commit: "0123456789abcdef" }, want: "Merged feature into main" },
    { d: { state: "merged" }, want: "main already had feature" },
    { d: { state: "conflict", conflicts: ["a.go"] }, want: "Merging into main conflicts in 1 file" },
    { d: { state: "conflict", conflicts: ["a.go", "b.go"] }, want: "Merging into main conflicts in 2 files" },
    { d: { state: "failed", reason: "tests_failed" }, want: "Nothing was merged into main" },
  ];
  for (const tc of headlines) {
    it(`heads ${tc.d.state} with "${tc.want}"`, () => {
      expect(deliveryHeadline(delivery(tc.d), "feature")).toBe(tc.want);
    });
  }
});

// A conflict or failure stands only for the code it was tried on: the
// report leaves merge_failed once the code or the summary changes.
describe("standingDelivery", () => {
  const conflict = delivery({ state: "conflict", reason: "conflict", conflicts: ["a.go"] });
  const cases: { name: string; d: Delivery; report: ReportState | null; want: DeliveryState }[] = [
    { name: "a conflict while the report says merge_failed", d: conflict, report: "merge_failed", want: "conflict" },
    { name: "a conflict after the agent reported again", d: conflict, report: "review", want: "none" },
    { name: "a failure after the code changed", d: delivery({ state: "failed" }), report: "review", want: "none" },
    { name: "a merge under way", d: delivery({ state: "merging" }), report: "merging", want: "merging" },
    { name: "a merge that landed", d: delivery({ state: "merged" }), report: "merged", want: "none" },
    { name: "nothing asked", d: none, report: "review", want: "none" },
  ];
  for (const tc of cases) {
    it(`shows ${tc.want} for ${tc.name}`, () => {
      expect(standingDelivery(tc.d, tc.report).state).toBe(tc.want);
    });
  }
});

describe("mergeTargets", () => {
  it("lists the worktree's base first, then other local branches, never its own", () => {
    const graph: RepoGraph = {
      repoId: "r1",
      repo: "shop",
      truncated: false,
      base: "main",
      commits: [],
      branches: [
        { name: "main", sha: "a", checkoutId: null, remote: false },
        { name: "release", sha: "b", checkoutId: null, remote: false },
        { name: "feature", sha: "c", checkoutId: "co-1", remote: false },
        { name: "origin/main", sha: "a", checkoutId: null, remote: true },
      ],
    };
    expect(mergeTargets(graph, { branch: "feature", base: "release" })).toEqual(["release", "main"]);
    expect(mergeTargets(graph, { branch: "feature", base: "main" })).toEqual(["main", "release"]);
  });
});
