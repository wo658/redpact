import type { AgentItem, ReportState, Run, VerdictState, VersionDiff } from "../api/types";

// The rules of the Report tab and the work header: which actions a piece of
// work offers (decisions 0014, 0015), what a fix request is built from
// (0020), and the short lines the review shows.

// HeaderKind picks the work header's buttons. "none" leaves only the More
// actions menu: tests are running, a merge stands, or there is nothing to
// review yet.
export type HeaderKind = "ready" | "blocked" | "broken" | "merge_failed" | "none";

// headerKind decides it from the report (null when it did not load), the
// checkout's verdict and whether a run is queued or under way. A merge that
// failed comes before the verdict: the person already decided to merge.
export function headerKind(w: { report: { state: ReportState } | null; verdict: VerdictState | null; testing: boolean }): HeaderKind {
  if (!w.report || w.testing) {
    return "none";
  }
  switch (w.report.state) {
    case "merging":
    case "merged":
    case "pr_open":
      return "none";
    case "merge_failed":
      return w.report.state;
  }
  if (w.verdict === "blocked") {
    return "blocked";
  }
  if (w.verdict === "unverified") {
    return "broken";
  }
  return w.report.state === "review" ? "ready" : "none";
}

// DeliveryMode is what the header's main action does with the work: merge
// it here (0015) or push it with a pull request (0025).
export type DeliveryMode = "merge" | "pr";

export const deliveryModeLabels: Record<DeliveryMode, string> = { merge: "Merge", pr: "Open PR" };

// deliveryTitle explains the header's main action, whose label is short:
// asking to deliver is the decision on the version the person read.
export function deliveryTitle(mode: DeliveryMode, version: number, into: string): string {
  return mode === "pr" ? `Open a pull request for v${version} into origin/${into}` : `Merge v${version} into ${into}`;
}

// A failed test whose failed cases can go into a change request (0020): the
// runtime takes one test of a run and the cases' indexes in it.
export interface FixTarget {
  test: string;
  cases: { index: number; name: string; isNew: boolean }[];
}

export function fixTargets(run: Pick<Run, "tests"> | null): FixTarget[] {
  return (run?.tests ?? []).flatMap((t) => {
    if (t.result !== "failed" || !t.cases) {
      return [];
    }
    const cases = t.cases.flatMap((c, index) =>
      c.status === "failed" ? [{ index, name: c.suite ? `${c.suite} > ${c.name}` : c.name, isNew: c.state === "new_failure" }] : [],
    );
    return cases.length > 0 ? [{ test: t.name, cases }] : [];
  });
}

// defaultCases are the cases a fix request starts with: the new failures,
// or every case when the base branch fails them all too.
export function defaultCases(t: FixTarget): number[] {
  const fresh = t.cases.filter((c) => c.isNew);
  return (fresh.length > 0 ? fresh : t.cases).map((c) => c.index);
}

// fixNote asks for a fix in words when no cases can be named: the tests
// that failed or did not run to their end.
export function fixNote(run: Pick<Run, "tests"> | null): string {
  const failing = (run?.tests ?? []).filter((t) => t.result === "failed" || t.result === "runner_failed").map((t) => t.name);
  if (failing.length === 0) {
    return "";
  }
  return `These tests fail: ${failing.join(", ")}. Fix them, run redpact test again and submit a new summary.`;
}

// toolFile is the file an ask agent's tool line read, for its file icon;
// null for patterns and anything else.
export function toolFile(item: AgentItem): string | null {
  return item.kind === "tool" && item.tool === "Read" && item.text ? item.text : null;
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

// diffLine sums up what changed from the version before.
export function diffLine(d: VersionDiff): string {
  const parts: string[] = [];
  if (d.commits.length > 0) {
    parts.push(plural(d.commits.length, "commit", "commits") + (d.commitsTruncated ? " or more" : ""));
  }
  if (d.totals.changed > 0) {
    parts.push(`${plural(d.totals.changed, "file", "files")} changed (+${d.totals.insertions} −${d.totals.deletions})`);
  }
  if (d.rewritten) {
    parts.push("history rewritten");
  }
  return `Since v${d.from.version}: ${parts.length > 0 ? parts.join(", ") : "no code changes"}`;
}
