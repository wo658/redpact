import { messages } from "./messages";
import type { Delivery, DeliveryState, RepoGraph, ReportState } from "../api/types";
import type { Tone } from "./report";

// The rules of merging: what a report's state lets
// a person ask for, and the words for where a delivery stands. Asking to
// merge, or to open a pull request, is the person's decision on the work;
// there is no approval apart from it.

export const deliveryTones: Record<DeliveryState, Tone> = {
  none: "plain",
  queued: "info",
  merging: "info",
  resolving: "info",
  pushing: "info",
  merged: "ok",
  pr_open: "ok",
  conflict: "bad",
  failed: "bad",
};

// deliveryInProgress: the merge manager still works on it.
export function deliveryInProgress(state: DeliveryState): boolean {
  return state === "queued" || state === "merging" || state === "resolving" || state === "pushing";
}

// mergeGate: whether a merge may be asked for now, and what is missing when
// not. The runtime accepts a delivery of a report in review, also after a
// merge that did not land; `report` is null until the agent submitted a
// summary.
export function mergeGate(report: ReportState | null): { allowed: boolean; why: string } {
  switch (report) {
    case null:
      return { allowed: false, why: messages.delivery.reportMissing };
    case "draft":
      return { allowed: false, why: messages.delivery.changesRequested };
    case "review":
      return { allowed: true, why: "" };
    case "merging":
      return { allowed: false, why: messages.delivery.mergeUnderway };
    case "merged":
      return { allowed: false, why: "Already merged." };
    case "pr_open":
      return { allowed: false, why: messages.delivery.pullRequestExists };
    case "merge_failed":
      // The failure stands for this code, so the runtime takes a retry.
      return { allowed: true, why: "" };
  }
}

// deliveryReasonText says in a sentence why nothing was landed.
export function deliveryReasonText(d: Pick<Delivery, "reason" | "into">): string {
  const into = d.into || "the target branch";
  switch (d.reason) {
    case "":
      return "";
    case "stale":
      return messages.delivery.staleReport;
    case "uncommitted":
      return messages.delivery.dirtyWorktree;
    case "conflict":
      return messages.delivery.conflict(into);
    case "tests_failed":
      return messages.delivery.testsFailed(into);
    case "target_moved":
      return messages.delivery.targetMoved(into);
    case "target_dirty":
      return messages.delivery.targetDirty(into);
    case "agent_failed":
      return messages.delivery.unresolvedConflict;
    case "agent_overreach":
      return messages.delivery.unrelatedChanges;
    case "base_not_merged":
      return messages.delivery.baseNotMerged(into);
    case "remote_diverged":
      return messages.delivery.remoteAhead;
    case "push_failed":
      return messages.delivery.pushFailed;
    case "gh_failed":
      return messages.delivery.pullRequestFailed;
    case "pr_closed":
      return messages.delivery.pullRequestClosed;
    case "canceled":
      return messages.delivery.mergeInterrupted;
    default:
      return `The merge manager gave this reason: ${d.reason as string}`;
  }
}

// deliveryRefusalText puts the runtime's error code for a refused merge or
// merge agent in plain words.
export function deliveryRefusalText(code: string): string {
  switch (code) {
    case "not_reviewable":
      return messages.delivery.reportUnavailable;
    case "version_mismatch":
      return messages.delivery.newerReport;
    case "already_delivering":
      return messages.delivery.mergeQueued;
    case "no_conflict":
      return messages.delivery.repairUnavailable;
    case "agent_running":
      return messages.delivery.repairUnderway;
    case "not_supported":
      return messages.delivery.unsupported;
    case "invalid_request":
      return messages.delivery.invalidTarget;
    case "pr_unavailable":
      return messages.delivery.pullRequestUnavailable;
    case "remote_changed":
      return messages.delivery.remoteChanged;
    case "not_found":
      return messages.delivery.unknownWorktree;
    case "shutting_down":
      return messages.delivery.restarting;
    default:
      return messages.runtimeRefused(code);
  }
}

// deliveryRefusalIsPause tells a refusal that goes away by itself, so the
// page shows it as a notice rather than an error: a restarting runtime
// takes the same merge once it is back.
export function deliveryRefusalIsPause(code: string): boolean {
  return code === "shutting_down";
}

const suffixes: Record<number, string> = { 1: "st", 2: "nd", 3: "rd" };

// ordinal names a place in a queue: 1st, 2nd, 11th.
export function ordinal(n: number): string {
  const teen = n % 100 >= 11 && n % 100 <= 13;
  return `${n}${teen ? "th" : (suffixes[n % 10] ?? "th")}`;
}

const fileCount = (n: number) => (n === 1 ? "1 file" : `${n} files`);

// deliveryHeadline names the delivery's state in one line.
export function deliveryHeadline(d: Delivery, branch: string): string {
  const into = d.into || "the target branch";
  switch (d.state) {
    case "none":
      return "";
    case "queued":
      return d.position
        ? `Waiting for its turn to merge into ${into}, ${ordinal(d.position)} in line`
        : `Waiting for its turn to merge into ${into}`;
    case "merging":
      return `Merging ${branch} into ${into} and running the tests`;
    case "resolving":
      return messages.delivery.repairInProgress;
    case "pushing":
      return `Pushing ${branch} for a pull request into ${into}`;
    case "pr_open":
      return `Pull request open: ${branch} into ${into}`;
    case "merged":
      // No merge commit: the branch was already part of the target.
      return d.commit ? `Merged ${branch} into ${into}` : `${into} already had ${branch}`;
    case "conflict":
      return `Merging into ${into} conflicts in ${fileCount(d.conflicts.length)}`;
    case "failed":
      return `Nothing was merged into ${into}`;
  }
}

const noDelivery: Delivery = {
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

// standingDelivery is the delivery a screen should show. A conflict or a
// failure stands only for the code it was tried on: once the report left
// merge_failed, the attempt is history and the report is reviewed again.
export function standingDelivery(d: Delivery, report: ReportState | null): Delivery {
  const stale = (d.state === "conflict" || d.state === "failed") && report !== "merge_failed";
  return d.state === "merged" || stale ? noDelivery : d;
}

// mergeTargets: the branches a worktree can be merged into. Its base first,
// then the other local branches; never its own.
export function mergeTargets(graph: RepoGraph, w: { branch: string; base: string }): string[] {
  const others = graph.branches.filter((b) => !b.remote && b.name !== w.base && b.name !== w.branch).map((b) => b.name);
  return [w.base, ...others];
}
