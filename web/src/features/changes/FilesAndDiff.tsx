import { uiCopy } from "../../ui/copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { PanelLeftClose, PanelLeftOpen } from "lucide-react";
import { useMemo, useState } from "react";
import { useCommitChanges } from "../../api/queries";
import type { FileChange } from "../../api/types";
import { lineDiff } from "../../model/diff";
import { CodeDiff, FileIcon, statusLetter, WrapToggle } from "../../ui/code";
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
// files as a tree with their counts and change letters, totalled at the top,
// beside the open file's diff. The tree can be resized, or hidden to give the
// diff the width.
// file, when given, is the one to open first, as a report links to it.
export function ChangedFiles({ data, file: initial }: { data: FileChange[]; file?: string }) {
  const { entries, file, select } = useChangedFiles(data, initial);
  const [tree, setTree] = useState(true);
  const split = useSideSplit({ name: "work-files", initial: 260, min: 180, mainMin: 360, side: "left" });
  const [wrap, setWrap] = useState(true);
  if (data.length === 0) {
    return (
      <section className="card">
        <StateMessage title={uiCopy.filesAndDiff.noFileChanges} />
      </section>
    );
  }
  const added = entries.reduce((n, e) => n + (e.additions ?? 0), 0);
  const deleted = entries.reduce((n, e) => n + (e.deletions ?? 0), 0);
  const name = file.path.split("/").at(-1)!;
  const toggleTree = (
    <Button
      color="secondary"
      variant="ghost"
      size="sm"
      uniform
      aria-label={tree ? "Hide files" : "Show files"}
      aria-expanded={tree}
      onClick={() => setTree(!tree)}
    >
      {tree ? <PanelLeftClose className="icon" aria-hidden="true" /> : <PanelLeftOpen className="icon" aria-hidden="true" />}
    </Button>
  );
  return (
    <div className="card files" style={{ ...split.style, flex: "1 1 0", minHeight: 360, overflow: "hidden" }}>
      {tree && (
        <section className="files-side" aria-labelledby="files-title">
          <div className="card-head">
            <h2 className="sr-only" id="files-title">
              Files
            </h2>
            <span className="t-meta mono" aria-label={`+${added} −${deleted} lines`}>
              <span className="add">+{added}</span> <span className="del">−{deleted}</span>
            </span>
            {toggleTree}
          </div>
          <FileTree entries={entries} selected={file.path} onSelect={select} label="Changed files" expandAll />
        </section>
      )}
      {tree && <SideSplitter label="Resize files" {...split} />}
      <section className="viewer" aria-labelledby="file-title">
        <div className="viewer-bar has-lead">
          {!tree && toggleTree}
          <span className="file-label" style={{ minWidth: 0 }}>
            <FileIcon path={file.path} />
            <h2 className="t-section ell" id="file-title" title={file.path}>
              {name}
            </h2>
          </span>
          <WrapToggle wrap={wrap} onChange={setWrap} />
        </div>
        <CodeDiff change={file} wrap={wrap} />
      </section>
    </div>
  );
}

// FilesAndDiff is a changed-file tree beside a diff viewer in one pane, for
// a commit's files in History.
export function FilesAndDiff({ data }: { data: FileChange[] }) {
  const { entries, file, select } = useChangedFiles(data);
  const [wrap, setWrap] = useState(true);
  const split = useSideSplit(historyFiles);
  if (data.length === 0) {
    return <StateMessage title={uiCopy.filesAndDiff.noFileChanges} />;
  }
  const stat = entries.find((e) => e.path === file.path)!;

  return (
    <div className="files" style={{ ...split.style, flex: "1 1 0", minHeight: 360 }}>
      <FileTree entries={entries} selected={file.path} onSelect={select} label="Changed files" expandAll />
      <SideSplitter label="Resize files" {...split} />
      <section className="viewer" aria-label={`File ${file.path}`}>
        <div className="viewer-bar">
          <span className="file-label" style={{ flex: "0 1 auto" }}>
            <FileIcon path={file.path} />
            <code className="ell" title={file.path}>
              {file.path}
            </code>
          </span>
          <span className="tree-stat" style={{ marginLeft: "auto" }}>
            <span className="add">+{stat.additions}</span> <span className="del">−{stat.deletions}</span>
          </span>
          <WrapToggle wrap={wrap} onChange={setWrap} />
        </div>
        <CodeDiff change={file} wrap={wrap} />
      </section>
    </div>
  );
}

// CommitFiles: the files one commit changed.
export function CommitFiles({ repo, sha }: { repo: string; sha: string }) {
  const { data, loading, error } = useCommitChanges(repo, sha);
  return data ? <FilesAndDiff data={data} /> : <Status loading={loading} error={error} />;
}
