import { ArrowRight, GitBranch } from "lucide-react";
import type { Reason, ReportState } from "@/api/generated/evidence";
import type { View } from "@/api/generated/report";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/ui/spinner";
import { VerdictBadge } from "./worktree-list";

const states: Record<ReportState, string> = {
  draft: "Draft",
  review: "In review",
  merging: "Merging",
  merged: "Merged",
  merge_failed: "Merge failed",
  pr_open: "Pull request open",
};
const reasons: Record<Reason, string> = {
  new_failures: "Some checks have failures the base branch doesn’t.",
  conflict: "The branches have conflicting changes.",
  base_moved: "The base branch changed after this run.",
  source_changed: "The code changed after testing started.",
  not_run: "Some checks didn’t finish.",
  not_compared: "Some failures couldn’t be compared with the base branch.",
  flaky: "Some checks passed and failed on the same code.",
  partial: "This run covered only part of the test suite.",
};

export type Review = Pick<View, "checkoutId" | "state" | "version"> & {
  facts: Pick<View["facts"], "branch" | "base" | "files" | "verdict">;
};

/** The caller owns merge eligibility. A click requests the merge directly. */
export function ReviewSummary({ report, onMerge }: { report: Review; onMerge?: (checkoutId: string) => void }) {
  const {
    facts: { branch, base, files, verdict },
    state,
    version,
    checkoutId,
  } = report;
  return (
    <section aria-label="Work report" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
        <GitBranch className="size-4" aria-hidden="true" />
        <span className="wrap-anywhere">{branch || "Detached HEAD"}</span>
        {base && (
          <>
            <ArrowRight aria-label="into" className="size-4" />
            <span className="wrap-anywhere">{base}</span>
          </>
        )}
      </div>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex flex-col gap-2">
          <div className="flex flex-wrap items-center gap-3">
            <h2 className="text-2xl font-semibold tracking-tight">{states[state]}</h2>
            <VerdictBadge state={verdict?.state ?? null} />
          </div>
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground tabular-nums">
            {version > 0 && <span>Report v{version}</span>}
            <span>
              {files.changed} {files.changed === 1 ? "file" : "files"}
            </span>
            <span className="text-accent-foreground">+{files.insertions}</span>
            <span className="text-destructive">−{files.deletions}</span>
          </div>
        </div>
        {state === "merging" ? (
          <Spinner aria-label="Merge in progress" />
        ) : (
          onMerge &&
          state === "review" && (
            <Button className="max-w-full" onClick={() => onMerge(checkoutId)}>
              <span className="truncate">{base ? "Merge into " + base : "Merge branch"}</span>
            </Button>
          )
        )}
      </div>
      {!!verdict?.reasons?.length && <p className="text-sm font-medium">{verdict.reasons.map((reason) => reasons[reason]).join(" ")}</p>}
    </section>
  );
}
