import { useMemo, useState } from "react";
import { useCommitChanges, useFile, useTree } from "../../api/queries";
import { statusLetter } from "../../ui/code";
import { FileTree } from "../../ui/FileTree";
import { FileViewer } from "../../ui/FileViewer";
import { historyFiles, SideSplitter, useSideSplit } from "../../ui/split";
import { Status } from "../../ui/status";

// CommitFileTree: the whole repository at a commit in a folder tree, with one
// file open; files the commit changed carry their change letter.
export function CommitFileTree({ repo, sha }: { repo: string; sha: string }) {
  const { data: paths, loading, error } = useTree(repo, sha);
  const { data: changed } = useCommitChanges(repo, sha);
  const [open, setOpen] = useState<string>();
  const split = useSideSplit(historyFiles);
  const entries = useMemo(() => {
    const touched = new Map((changed ?? []).map((f) => [f.path, statusLetter[f.status]]));
    return (paths ?? []).map((path) => ({ path, status: touched.get(path) }));
  }, [paths, changed]);
  if (!paths || !changed) {
    return <Status loading={loading} error={error} />;
  }
  const file = open ?? changed.find((f) => f.new)?.path ?? paths[0];
  return (
    <div className="files" style={{ ...split.style, flex: "1 1 0" }}>
      <FileTree entries={entries} selected={file} onSelect={setOpen} label={`Files at ${sha.slice(0, 7)}`} />
      <SideSplitter label="Resize files" {...split} />
      {file && <OpenFile repo={repo} sha={sha} path={file} />}
    </div>
  );
}

function OpenFile({ repo, sha, path }: { repo: string; sha: string; path: string }) {
  const { data, loading, error } = useFile(repo, sha, path);
  if (data === undefined) {
    return <Status loading={loading} error={error} />;
  }
  return <FileViewer path={path} lines={data} />;
}
