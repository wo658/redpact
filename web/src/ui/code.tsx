import { uiCopy } from "./copy";
import { Fragment, useMemo, useRef } from "react";
import { Decoration, Diff, Hunk, parseDiff, tokenize, type HunkData } from "react-diff-view";
import refractor from "refractor";
import type { FileChange } from "../api/types";
import { fileIconUrl, folderIconUrl } from "../model/fileIcons";
import { languageFor, toUnifiedDiff } from "../model/unifiedDiff";
import { FileBar } from "./FileBar";

// Code views built on the libraries the earlier Redpact web app used:
// react-diff-view for diffs, refractor for highlighting and @headless-tree for
// file trees (FileTree.tsx), with Material Icon Theme file icons. Colors come from the
// tokens in index.css.

// Material icons ship a variant for light backgrounds for some files.
function MaterialIcon({ normal, light }: { normal: string; light: string }) {
  if (normal === light) {
    return <img src={normal} alt="" className="mi" />;
  }
  return (
    <>
      <img src={light} alt="" className="mi dark:hidden" />
      <img src={normal} alt="" className="mi hidden dark:block" />
    </>
  );
}

export function FileIcon({ path }: { path: string }) {
  return <MaterialIcon normal={fileIconUrl(path)} light={fileIconUrl(path, true)} />;
}

export function FolderIcon({ path, expanded }: { path: string; expanded: boolean }) {
  return <MaterialIcon normal={folderIconUrl(path, expanded)} light={folderIconUrl(path, expanded, true)} />;
}

// StatusMark is a change's kind in a small colored square.
// The change letter Git prints for a file: added, modified, deleted.
export const statusLetter = { added: "A", modified: "M", deleted: "D" } as const;

const statusSquare = { A: "bg-insert", M: "bg-warn", D: "bg-delete" } as const;
const statusName = { A: "added", M: "modified", D: "deleted" } as const;
export function StatusMark({ status }: { status: "A" | "M" | "D" }) {
  return (
    <span
      title={statusName[status]}
      className={`flex size-3.5 shrink-0 items-center justify-center rounded-[3px] font-mono text-[0.5625rem] font-bold leading-none text-white ${statusSquare[status]}`}
    >
      {status}
    </span>
  );
}

function highlight(hunks: HunkData[], path: string) {
  const language = languageFor(path);
  if (!language || !refractor.registered(language)) {
    return undefined;
  }
  // refractor's typings are local and narrower than the library's own type.
  return tokenize(hunks, { highlight: true, language, refractor: refractor as never });
}

// changeRuns counts a diff's changes as Xcode does: each block of added or
// removed lines between unchanged ones counts once.
export function changeRuns(hunks: HunkData[]): number {
  let runs = 0;
  for (const h of hunks) {
    let inRun = false;
    for (const c of h.changes) {
      const changed = c.type !== "normal";
      if (changed && !inRun) {
        runs++;
      }
      inRun = changed;
    }
  }
  return runs;
}

// unchangedBefore is how many unchanged lines the diff leaves out before
// hunk i, counted on the side the file has.
function unchangedBefore(hunks: HunkData[], i: number): number {
  const h = hunks[i];
  const prev = hunks[i - 1];
  if (h.newLines > 0) {
    return h.newStart - (prev ? prev.newStart + prev.newLines : 1);
  }
  return h.oldStart - (prev ? prev.oldStart + prev.oldLines : 1);
}

// CodeDiff shows one file's change as Xcode's code review does, under the
// file's bar: one gutter of new line numbers (a removed line has none), a
// blue bar beside each changed block, faint green and red rows and no +/-
// marks. The unchanged lines it leaves out fold into one "N unchanged
// lines" row in place of git's @@ header, whose numbers the gutter already
// shows. Lines always wrap: a line cut at the edge can hide the change.
export function CodeDiff({ change }: { change: FileChange }) {
  const file = useMemo(() => parseDiff(toUnifiedDiff(change))[0], [change]);
  const tokens = useMemo(() => (file ? highlight(file.hunks, change.path) : undefined), [file, change.path]);
  const box = useRef<HTMLDivElement>(null);
  const at = useRef(-1);
  const runs = file ? changeRuns(file.hunks) : 0;
  // step scrolls to the previous or next changed block, wrapping around.
  const step = (by: 1 | -1) => {
    const starts: HTMLElement[] = [];
    let prev = false;
    for (const row of box.current?.querySelectorAll<HTMLElement>("tr") ?? []) {
      const changed = row.querySelector(".diff-code-insert, .diff-code-delete") !== null;
      if (changed && !prev) {
        starts.push(row);
      }
      prev = changed;
    }
    if (starts.length === 0) {
      return;
    }
    at.current = (at.current + by + starts.length) % starts.length;
    starts[at.current].scrollIntoView?.({ block: "center" });
  };
  const bar = <FileBar path={change.path} changes={runs} onPrevious={() => step(-1)} onNext={() => step(1)} />;
  if (!file || file.hunks.length === 0) {
    return (
      <>
        {bar}
        <p className="p-3 text-sm text-muted">{uiCopy.code.noTextChanges}</p>
      </>
    );
  }
  return (
    <>
      {bar}
      <div ref={box} className="min-h-0 flex-1 overflow-auto bg-surface">
        <Diff className="diff-xcode diff-wrap" viewType="unified" diffType={file.type} hunks={file.hunks} tokens={tokens}>
          {(hunks) =>
            hunks.map((h, i) => {
              const gap = unchangedBefore(hunks, i);
              return (
                <Fragment key={h.content}>
                  {gap > 0 && (
                    <Decoration>
                      <span className="diff-fold">⋯ {gap === 1 ? "1 unchanged line" : `${gap} unchanged lines`}</span>
                    </Decoration>
                  )}
                  <Hunk hunk={h} />
                </Fragment>
              );
            })
          }
        </Diff>
      </div>
    </>
  );
}

// CodeSource shows a whole file with line numbers and highlighting; lines a
// change added can be marked.
export function CodeSource({ path, lines, added }: { path: string; lines: string[]; added?: Set<number> }) {
  const hunks = useMemo<HunkData[]>(
    () =>
      lines.length === 0
        ? []
        : [
            {
              content: "source",
              oldStart: 1,
              newStart: 1,
              oldLines: lines.length,
              newLines: lines.length,
              changes: lines.map((content, i) =>
                added?.has(i + 1)
                  ? { type: "insert", isInsert: true, content, lineNumber: i + 1 }
                  : { type: "normal", isNormal: true, content, oldLineNumber: i + 1, newLineNumber: i + 1 },
              ),
            },
          ],
    [lines, added],
  );
  const tokens = useMemo(() => highlight(hunks, path), [hunks, path]);
  if (hunks.length === 0) {
    return <p className="p-3 text-sm text-muted">{uiCopy.code.emptyFile}</p>;
  }
  return (
    <div className="min-h-0 flex-1 overflow-auto bg-surface">
      <Diff className="diff-source diff-xcode diff-wrap" viewType="unified" diffType="modify" hunks={hunks} tokens={tokens}>
        {(hs) => hs.map((h) => <Hunk key={h.content} hunk={h} />)}
      </Diff>
    </div>
  );
}
