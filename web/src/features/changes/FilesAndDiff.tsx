import { uiCopy } from "../../ui/copy";
import { useId, useMemo, useState } from "react";
import { useCommitChanges } from "../../api/queries";
import type { FileChange } from "../../api/types";
import { lineDiff } from "../../model/diff";
import { CodeDiff, statusLetter } from "../../ui/code";
import { FileTree, type TreeEntry } from "../../ui/FileTree";
import { StateMessage } from "../../ui/StateMessage";
import { historyFiles, SideSplitter, useSideSplit } from "../../ui/split";
import { Status } from "../../ui/status";

function fileStat(f: FileChange) {
  const lines = lineDiff(f.old, f.new).flatMap((h) => h.lines);
  return { additions: lines.filter((l) => l.kind === "add").length, deletions: lines.filter((l) => l.kind === "del").length };
}

// useChangedFiles keeps the tree's entries and the open file of a change.
function useChangedFiles(data: FileChange[], initial?: string) {
  const [path, setPath] = useState<string | undefined>(initial);
  const entries = useMemo<TreeEntry[]>(() => data.map((f) => ({ path: f.path, status: statusLetter[f.status], ...fileStat(f) })), [data]);
  const file = data.find((f) => f.path === path) ?? data[0];
  return { entries, file, select: setPath };
}

// ChangedFiles lays a change out as one pane filling the page: the changed
// files as a tree with their counts and change letters beside the open
// file's diff. The tree can be resized; it has no hide toggle, as Xcode's.
// file, when given, is the one to open first, as a report links to it.
export function ChangedFiles({ data, file: initial }: { data: FileChange[]; file?: string }) {
  const { entries, file, select } = useChangedFiles(data, initial);
  const split = useSideSplit({ name: "work-files", initial: 260, min: 180, mainMin: 360, side: "left" });
  if (data.length === 0) {
    return (
      <section className="card">
        <StateMessage title={uiCopy.filesAndDiff.noFileChanges} />
      </section>
    );
  }
  return (
    <div className="card files" style={{ ...split.style, flex: "1 1 0", minHeight: 360, overflow: "hidden" }}>
      <section className="files-side" aria-labelledby="files-title">
        {/* The totals are on the Diff tab, so the list starts with the files. */}
        <h2 className="sr-only" id="files-title">
          Files
        </h2>
        <FileTree entries={entries} selected={file.path} onSelect={select} label="Changed files" expandAll main />
      </section>
      <SideSplitter label="Resize files" {...split} />
      <FileDiff file={file} />
    </div>
  );
}

// FileDiff is the open file's diff, named by the file for screen readers.
function FileDiff({ file }: { file: FileChange }) {
  const id = useId();
  return (
    <section className="viewer" aria-labelledby={id}>
      <h2 className="sr-only" id={id} title={file.path}>
        {file.path.split("/").at(-1)}
      </h2>
      <CodeDiff change={file} />
    </section>
  );
}

// FilesAndDiff is a changed-file tree beside a diff viewer in one pane, for
// a commit's files in History.
export function FilesAndDiff({ data }: { data: FileChange[] }) {
  const { entries, file, select } = useChangedFiles(data);
  const split = useSideSplit(historyFiles);
  if (data.length === 0) {
    return <StateMessage title={uiCopy.filesAndDiff.noFileChanges} />;
  }
  return (
    <div className="files" style={{ ...split.style, flex: "1 1 0", minHeight: 360 }}>
      <FileTree entries={entries} selected={file.path} onSelect={select} label="Changed files" expandAll />
      <SideSplitter label="Resize files" {...split} />
      <FileDiff file={file} />
    </div>
  );
}

// CommitFiles: the files one commit changed.
export function CommitFiles({ repo, sha }: { repo: string; sha: string }) {
  const { data, loading, error } = useCommitChanges(repo, sha);
  return data ? <FilesAndDiff data={data} /> : <Status loading={loading} error={error} />;
}
