import { uiCopy } from "./copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { WrapText } from "lucide-react";
import { Fragment, useMemo } from "react";
import { Decoration, Diff, Hunk, parseDiff, tokenize, type HunkData } from "react-diff-view";
import refractor from "refractor";
import type { FileChange } from "../api/types";
import { fileIconUrl, folderIconUrl } from "../model/fileIcons";
import { languageFor, toUnifiedDiff } from "../model/unifiedDiff";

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

// WrapToggle turns line wrapping in a code view on and off. Wrapping is the
// default: a line cut at the viewer's edge can hide the very change under
// review.
export function WrapToggle({ wrap, onChange }: { wrap: boolean; onChange: (wrap: boolean) => void }) {
  return (
    <Button color="secondary" variant="ghost" size="sm" uniform aria-label="Wrap lines" aria-pressed={wrap} onClick={() => onChange(!wrap)}>
      <WrapText className="icon" aria-hidden="true" />
    </Button>
  );
}

// CodeDiff shows one file's change as a unified diff.
export function CodeDiff({ change, wrap = true }: { change: FileChange; wrap?: boolean }) {
  const file = useMemo(() => parseDiff(toUnifiedDiff(change))[0], [change]);
  const tokens = useMemo(() => (file ? highlight(file.hunks, change.path) : undefined), [file, change.path]);
  if (!file || file.hunks.length === 0) {
    return <p className="p-3 text-sm text-muted">{uiCopy.code.noTextChanges}</p>;
  }
  return (
    <div className="min-h-0 flex-1 overflow-auto bg-surface">
      <Diff className={wrap ? "diff-wrap" : undefined} viewType="unified" diffType={file.type} hunks={file.hunks} tokens={tokens}>
        {(hunks) =>
          hunks.map((h) => (
            <Fragment key={h.content}>
              <Decoration>
                <span className="block bg-hover px-3 py-1 font-mono text-xs text-muted">{h.content}</span>
              </Decoration>
              <Hunk hunk={h} />
            </Fragment>
          ))
        }
      </Diff>
    </div>
  );
}

// CodeSource shows a whole file with line numbers and highlighting; lines a
// change added can be marked.
export function CodeSource({ path, lines, added, wrap = true }: { path: string; lines: string[]; added?: Set<number>; wrap?: boolean }) {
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
      <Diff className={wrap ? "diff-source diff-wrap" : "diff-source"} viewType="unified" diffType="modify" hunks={hunks} tokens={tokens}>
        {(hs) => hs.map((h) => <Hunk key={h.content} hunk={h} />)}
      </Diff>
    </div>
  );
}
