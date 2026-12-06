import { AuthorAvatar } from "./AuthorAvatar";
import { uiCopy } from "../../ui/copy";
import { Button, ButtonLink } from "@openai/apps-sdk-ui/components/Button";
import { ArrowRight, Copy } from "lucide-react";
import { Fragment, useMemo } from "react";
import { useCommitChanges } from "../../api/queries";
import type { GraphCommit, WorkItem } from "../../api/types";
import { verdictTones } from "../../model/report";
import { routeHref } from "../../model/route";
import { copyText } from "../../ui/clipboard";
import { statusLetter } from "../../ui/code";
import { FileTree } from "../../ui/FileTree";
import { navigate } from "../../ui/router";
import { Status } from "../../ui/status";
import { useNow } from "./useNow";
import { ago } from "./graphRows";

const verdictTone = { ok: "pass", bad: "fail", warn: "warn", info: "idle", plain: "idle" } as const;
const short = (sha: string) => (sha.startsWith("wip:") ? sha : sha.slice(0, 7));

// CommitInfo is the Commit tab: the subject, then who made it, when, its SHA
// to copy and its parents to jump to; for an agent's commit, a way to its
// review; beside it the files it changed. `wip` marks a worktree's
// uncommitted changes, which have no SHA.
export function CommitInfo({
  repo,
  commit: c,
  wip,
  w,
  onSelect,
  now: fixedNow,
}: {
  repo: string;
  commit: GraphCommit;
  wip: boolean;
  w: WorkItem | undefined;
  onSelect: (sha: string) => void;
  // A fixed clock, for tests.
  now?: number;
}) {
  const clock = useNow();
  const now = fixedNow ?? clock;
  const dot = <span aria-hidden="true">·</span>;
  return (
    <div className="card-pad commit-info">
      <div className="commit-main">
        <div className="stack is-stretch">
          <h2 className="t-section ell" title={wip ? undefined : c.message}>
            {wip ? "Uncommitted changes" : c.message}
          </h2>
          <div className="t-meta row row-wrap">
            <span>
              {!wip && <AuthorAvatar name={c.author} />}
              {c.author}
            </span>
            {dot}
            <span title={new Date(c.at).toLocaleString("en-US", { dateStyle: "long", timeStyle: "medium" })}>{ago(c.at, now)}</span>
            {!wip && (
              <>
                {dot}
                <span className="row is-tight" style={{ display: "inline-flex" }}>
                  <code>{short(c.sha)}</code>
                  <Button
                    color="secondary"
                    variant="ghost"
                    size="sm"
                    pill
                    uniform
                    aria-label={`Copy SHA ${short(c.sha)}`}
                    onClick={() => {
                      copyText(c.sha).catch(() => {});
                    }}
                  >
                    <Copy className="icon" aria-hidden="true" />
                  </Button>
                </span>
              </>
            )}
            {c.parents.length > 0 && (
              <>
                {dot}
                <span>
                  {c.parents.length === 1 ? "Parent" : "Parents"}{" "}
                  {c.parents.map((p, i) => (
                    <Fragment key={p}>
                      {i > 0 && ", "}
                      <button
                        type="button"
                        style={{ color: "var(--accent-text)" }}
                        aria-label={`Go to parent commit ${short(p)}`}
                        onClick={() => onSelect(p)}
                      >
                        <code>{short(p)}</code>
                      </button>
                    </Fragment>
                  ))}
                </span>
              </>
            )}
            {c.verdict && (
              <>
                {dot}
                <span title={uiCopy.commitInfo.verdictOfTheRunOnThisCommits}>
                  Verdict <span className={`tone-${verdictTone[verdictTones[c.verdict]]}`}>{c.verdict}</span>
                </span>
              </>
            )}
          </div>
        </div>
        {w && (
          <div className="row row-wrap is-loose">
            <span className="t-label">{uiCopy.commitInfo.partOfAgentWork}</span>
            <code className="t-strong ell" style={{ minWidth: 0 }} title={w.branch}>
              {w.branch}
            </code>
            <ButtonLink
              color="secondary"
              variant="outline"
              size="sm"
              pill
              href={routeHref({ page: "work", checkout: w.checkoutId, tab: "report" })}
            >
              Open the review
              <ArrowRight className="icon" aria-hidden="true" />
            </ButtonLink>
          </div>
        )}
      </div>
      <div className="commit-files">
        <span className="t-label">Changed files</span>
        <ChangedFiles repo={repo} sha={c.sha} />
      </div>
    </div>
  );
}

// ChangedFiles lists the commit's files as a tree; a file opens the Changes tab.
function ChangedFiles({ repo, sha }: { repo: string; sha: string }) {
  const { data, loading, error } = useCommitChanges(repo, sha);
  const entries = useMemo(() => (data ?? []).map((f) => ({ path: f.path, status: statusLetter[f.status] })), [data]);
  if (!data) {
    return <Status loading={loading} error={error} />;
  }
  if (data.length === 0) {
    return <span className="t-meta">{uiCopy.commitInfo.noFilesChanged}</span>;
  }
  return (
    <FileTree
      entries={entries}
      selected={undefined}
      onSelect={() => navigate({ page: "history", tab: "changes" })}
      label="Files this commit changed"
      expandAll
    />
  );
}
