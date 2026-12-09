import type { Inbox, InboxGroup, InboxReason, InboxRow, InboxRun, Repo, Run, WorkItem } from "../api/types";

// A short stand-in for the runtime's inbox rules (internal/board):
// enough to place the mock's work in the groups the screens show, with the
// reasons in the runtime's order.

const order: InboxGroup[] = ["needs_you", "blocked", "in_progress", "unsubmitted", "idle", "done"];

function place(w: WorkItem, run: Run | undefined): [InboxGroup, InboxReason[]] {
  const d = w.delivery;
  const busy: InboxReason[] = [];
  if (run?.status === "running") {
    busy.push({ kind: "running", detail: run.id });
  }
  if (w.queuePosition !== null) {
    busy.push({ kind: "queued", count: w.queuePosition });
  }
  if (d.state === "queued" || d.state === "merging" || d.state === "resolving" || d.state === "pushing") {
    busy.push({ kind: "delivering", detail: d.state });
  }
  if (busy.length > 0) {
    return ["in_progress", busy];
  }
  if (d.state === "merged" || w.landed) {
    return ["done", [{ kind: "merged" }]];
  }
  if (d.state === "pr_open") {
    return ["done", [{ kind: "pr_open", detail: d.url }]];
  }
  if (d.state === "conflict" || d.state === "failed") {
    return ["blocked", [{ kind: "delivery_failed", paths: d.conflicts, count: d.conflicts.length }]];
  }
  if (!w.verdict) {
    if (!w.report && ((w.ahead ?? 0) > 0 || (w.uncommitted?.files ?? 0) > 0)) {
      return ["unsubmitted", [{ kind: "unsubmitted", count: w.ahead ?? 0 }]];
    }
    return ["idle", [{ kind: "not_tested" }]];
  }
  const why = w.verdict.reasons.map((kind): InboxReason => {
    switch (kind) {
      case "conflict":
        return { kind, paths: run?.conflicts ?? [], count: run?.conflicts?.length ?? 0 };
      case "base_moved":
        return { kind, count: w.behind ?? 0 };
      default:
        return { kind, count: 2 };
    }
  });
  if (w.verdict.state === "blocked" || w.verdict.state === "unverified") {
    return ["blocked", why];
  }
  const report = w.report?.state;
  if (report === "review") {
    return ["needs_you", [{ kind: report }, ...why]];
  }
  return w.verdict.state === "ready" ? ["in_progress", [{ kind: "no_report" }]] : ["in_progress", why];
}

function progress(run: Run): InboxRun {
  return {
    id: run.id,
    status: run.status,
    tests: run.tests.map((t) => ({ test: t.name, status: t.status, ...(t.result ? { result: t.result } : {}) })),
  };
}

// mockInbox places the work of the repository that has it; runOf gives a
// checkout's latest run.
export function mockInbox(
  projectId: string,
  repo: Repo | undefined,
  items: WorkItem[],
  runOf: (checkoutId: string) => Run | undefined,
): Inbox {
  const rows: InboxRow[] = repo
    ? items.map((w) => {
        const run = runOf(w.checkoutId);
        const [placed, reasons] = place(w, run);
        let group = placed;
        if (group !== "done" && w.uncommitted) {
          reasons.push({ kind: "uncommitted", count: w.uncommitted.files });
        }
        // Work nobody tested yet is under way while an agent writes it.
        if (group !== "done" && w.agentState !== "idle") {
          reasons.push({ kind: "agent_active", detail: w.agentState });
          group = group === "idle" || group === "unsubmitted" ? "in_progress" : group;
        }
        const active = run?.status === "running" ? progress(run) : null;
        return { ...w, repoId: repo.id, repo: repo.name, group, reasons, run: active };
      })
    : [];
  // A stable sort keeps the board's order within a group.
  rows.sort((a, b) => order.indexOf(a.group) - order.indexOf(b.group));
  const counts = Object.fromEntries(order.map((g) => [g, rows.filter((r) => r.group === g).length])) as Record<InboxGroup, number>;
  return { projectId, counts, rows, warnings: [] };
}
