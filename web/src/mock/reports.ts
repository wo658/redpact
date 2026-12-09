import { ApiError } from "../api/client";
import type { ChangeRequest, DeliveryState, ReportState, ReportVersion } from "../api/types";

// The stored part of a work report and the rules the screens
// can be clicked through with. The runtime compares source states; the mock
// keeps a flag that stands for what such a comparison finds.

export interface StoredReport {
  version: number;
  // stale: the code changed after the summary was written.
  summary: { text: string; format: "html" | "markdown" | "text"; at: string; stale: boolean } | null;
  changeRequests: ChangeRequest[];
  versions: ReportVersion[];
  // Set by the merge manager; it wins over the other states.
  merge: "merging" | "merged" | "merge_failed" | "pr_open" | null;
  submittedAt: string | null;
  updatedAt: string | null;
}

// firstDraft stands for the summary a sent-back report first came with: its
// opening section, before the sections the agent added on request.
const firstDraft = (text: string) => text.split(/\n#{2,} /)[0].split(/(?<=\.) /)[0];

export function emptyReport(): StoredReport {
  return { version: 0, summary: null, changeRequests: [], versions: [], merge: null, submittedAt: null, updatedAt: null };
}

// seedReport stores what led to a state: each seeded checkout shows one.
// `sentBack` is a change request the first summary got; the summary shown is
// then the second, which closed it; the first was its opening sentence.
// `asking` is a change request still open on the summary shown.
export function seedReport(
  state: ReportState,
  text: string,
  at: string,
  sentBack: string | null,
  format: "html" | "markdown" | "text" = "text",
  asking: string | null = null,
): StoredReport {
  const r = emptyReport();
  r.version = sentBack ? 2 : 1;
  r.summary = { text, format, at, stale: false };
  r.submittedAt = at;
  r.updatedAt = at;
  if (sentBack) {
    r.changeRequests = [{ id: 1, body: sentBack, at, open: false, version: 1, answeredBy: 2 }];
    // Only the latest version's format is on record, so the earlier one is
    // plain text: the first draft without its Markdown.
    const plain = firstDraft(text)
      .replace(/^#+ .*$/gm, "")
      .replace(/\*\*/g, "")
      .trim();
    r.versions.push({ version: 1, head: "", submittedAt: at, summary: plain });
  }
  r.versions.push({ version: r.version, head: "", submittedAt: at, summary: text });
  if (asking) {
    r.changeRequests.push({ id: r.changeRequests.length + 1, body: asking, at, open: true, version: r.version, answeredBy: null });
  }
  if (state === "merging" || state === "merged" || state === "merge_failed") {
    r.merge = state;
  }
  return r;
}

// mergeFor is what a delivery's state makes of the report.
export function mergeFor(state: DeliveryState): StoredReport["merge"] {
  switch (state) {
    case "none":
      return null;
    case "queued":
    case "merging":
    case "resolving":
    case "pushing":
      return "merging";
    case "merged":
      return "merged";
    case "pr_open":
      return "pr_open";
    case "conflict":
    case "failed":
      return "merge_failed";
  }
}

export function reportState(r: StoredReport): ReportState {
  if (r.merge) {
    return r.merge;
  }
  if (!r.summary || r.changeRequests.some((c) => c.open)) {
    return "draft";
  }
  return "review";
}

// checkMerge refuses a merge the runtime would refuse: asking to merge is
// the decision on the `version` the person read, in review or after a merge
// that did not land.
export function checkMerge(r: StoredReport, version: number): void {
  const state = reportState(r);
  if (state === "merging") {
    throw new ApiError("already_delivering", 409);
  }
  if (state !== "review" && state !== "merge_failed") {
    throw new ApiError("not_reviewable", 409);
  }
  if (version !== r.version) {
    throw new ApiError("version_mismatch", 409);
  }
}

// requestChanges opens a change request under the next number. A merge that
// did not land no longer stands: the person wants other work now.
export function requestChanges(r: StoredReport, body: string, at: string): void {
  if (body.trim() === "") {
    throw new ApiError("invalid_request", 400);
  }
  r.changeRequests.push({ id: r.changeRequests.length + 1, body: body.trim(), at, open: true, version: r.version, answeredBy: null });
  if (r.merge === "merge_failed") {
    r.merge = null;
  }
  r.updatedAt = at;
}

// conflictRequest is the change request the merge manager adds after a
// conflict. Unlike a person's it keeps the failed merge
// standing.
export function conflictRequest(r: StoredReport, body: string, at: string): void {
  r.changeRequests.push({ id: r.changeRequests.length + 1, body, at, open: true, by: "redpact", version: r.version, answeredBy: null });
  r.updatedAt = at;
}
