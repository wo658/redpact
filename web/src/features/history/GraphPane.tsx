import { AuthorAvatar } from "./AuthorAvatar";
import { uiCopy } from "../../ui/copy";
import { ArrowUp } from "lucide-react";
import { useEffect, useRef, type KeyboardEvent } from "react";
import type { GraphBranch, WorkItem } from "../../api/types";
import { verdictTones } from "../../model/report";
import type { CommitGraphData } from "./graphData";
import { useNow } from "./useNow";
import { ago, branchWord, graphWidth, laneClass, laneX, ROW, rowStrokes } from "./graphRows";

const verdictTone = { ok: "pass", bad: "fail", warn: "warn", info: "idle", plain: "idle" } as const;

// RefChip labels a branch at its commit: a remote ref in a plain outline, a
// local branch outlined in its lane's colour, and an agent's branch with the
// one word that says where its work stands.
function RefChip({ b, lane, w }: { b: GraphBranch; lane: number; w: WorkItem | undefined }) {
  if (b.remote) {
    return <span className="chip chip-remote">{b.name}</span>;
  }
  const word = w ? branchWord(w) : null;
  return (
    <span className={`chip ref ${laneClass(lane)}`}>
      {b.name}
      {word && (
        <>
          <span aria-hidden="true">·</span>
          <span className={`tone-${word.tone}`}>{word.word}</span>
        </>
      )}
    </span>
  );
}

// GraphPane is the commit list of the History view: one row per commit with
// its lanes, branch labels, message, author, age and short SHA, newest first.
// Working-changes rows stand for a worktree's uncommitted files.
export function GraphPane({
  d,
  selected,
  onSelect,
  now: fixedNow,
}: {
  d: CommitGraphData;
  selected: string | undefined;
  onSelect: (sha: string) => void;
  // A fixed clock, for tests.
  now?: number;
}) {
  const clock = useNow();
  const now = fixedNow ?? clock;
  const list = useRef<HTMLUListElement>(null);
  const width = graphWidth(d.lanes);
  const columns = `${width}px minmax(0, 1fr) 96px 64px 96px`;

  // Selection made outside the list (the sidebar, a parent link) scrolls to it.
  useEffect(() => {
    const at = d.rows.findIndex((r) => r.sha === selected);
    const el = list.current?.querySelectorAll<HTMLElement>(".g-row")[at];
    el?.scrollIntoView?.({ block: "nearest" });
  }, [selected, d.rows]);

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") {
      return;
    }
    e.preventDefault();
    const at = d.rows.findIndex((r) => r.sha === selected);
    const next = Math.min(d.rows.length - 1, Math.max(0, at + (e.key === "ArrowDown" ? 1 : -1)));
    if (next === at) {
      return;
    }
    onSelect(d.rows[next].sha);
    list.current?.querySelectorAll<HTMLElement>(".g-row")[next]?.focus();
  };

  return (
    <ul ref={list} aria-label="Commits" data-list="main" onKeyDown={onKeyDown}>
      {d.rows.map((r, i) => {
        const c = r.commit;
        const on = r.sha === selected;
        const heads = d.heads(r.sha);
        const labelled = heads.some((b) => !b.remote && b.checkoutId);
        return (
          <li key={r.sha}>
            <button
              type="button"
              className={`g-row${on ? " is-on" : ""}`}
              aria-pressed={on}
              onClick={() => onSelect(r.sha)}
              style={{ gridTemplateColumns: columns }}
            >
              <svg aria-hidden="true" viewBox={`0 0 ${width} ${ROW}`} style={{ width }}>
                {rowStrokes(d.rows[i - 1], r).map((s) => (
                  <path key={s.d} d={s.d} className={laneClass(s.lane)} />
                ))}
                <circle
                  cx={laneX(r.col)}
                  cy={ROW / 2}
                  r={on ? 5 : 4}
                  className={laneClass(r.col)}
                  style={r.wip ? { fill: "var(--surface)", stroke: "var(--lane)" } : undefined}
                />
              </svg>
              <span className="g-msg">
                {heads.map((b) => (
                  <RefChip key={b.name} b={b} lane={r.col} w={d.itemOf(b.checkoutId)} />
                ))}
                <span className="ell" title={r.wip ? undefined : c.message}>
                  {r.wip ? "Uncommitted changes" : c.message}
                </span>
              </span>
              <span className="t-meta ell">
                {!r.wip && <AuthorAvatar name={c.author} />}
                {c.author}
              </span>
              <span className="t-meta t-num ell">{ago(c.at, now)}</span>
              <span className="g-sha t-meta">
                {c.verdict && !labelled && (
                  <span
                    role="img"
                    aria-label={`Verdict ${c.verdict}`}
                    title={`Verdict ${c.verdict}`}
                    className={`tone-${verdictTone[verdictTones[c.verdict]]}`}
                  >
                    ●
                  </span>
                )}
                {d.unpushed(r.sha) && (
                  <span role="img" aria-label="Not pushed" title={uiCopy.graphPane.notPushed} style={{ display: "inline-flex" }}>
                    <ArrowUp className="icon icon-sm" aria-hidden="true" />
                  </span>
                )}
                {!r.wip && <code>{r.sha.slice(0, 7)}</code>}
              </span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}
