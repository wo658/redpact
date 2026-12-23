import { useMemo, useState, type ReactNode } from "react";
import { FileIcon, FolderIcon } from "./file-icon";
import { ChevronRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ResizablePane } from "@/components/ui/resizable";
import { LineCounts } from "./line-counts";
import type { FileStat, Status } from "@/api/generated/git";

type Entry = { path: string; status?: Status };
type Directory = { folders: Map<string, Directory>; files: Entry[] };
function organize(entries: (Entry | string)[]) {
  const root: Directory = { folders: new Map(), files: [] };
  for (const item of entries) {
    const file = typeof item === "string" ? { path: item } : item;
    let dir = root;
    for (const name of file.path.split("/").slice(0, -1)) {
      let folder = dir.folders.get(name);
      if (!folder) {
        folder = { folders: new Map(), files: [] };
        dir.folders.set(name, folder);
      }
      dir = folder;
    }
    dir.files.push(file);
  }
  return root;
}
const statusColors = { added: "text-success", deleted: "text-destructive", modified: "text-primary" };
export function CommitFiles({
  entries,
  counts,
  selected,
  onSelect,
  truncated,
  children,
}: {
  entries: (Entry | string)[];
  counts?: ReadonlyMap<string, FileStat>;
  selected: string;
  onSelect: (path: string) => void;
  truncated: boolean;
  children: ReactNode;
}) {
  return (
    <div className="flex h-full min-w-0 flex-col text-sm sm:flex-row">
      <ResizablePane
        as="nav"
        name="commit-files"
        label="File list width"
        edge="right"
        min={140}
        max={720}
        handleClassName="hidden sm:block"
        aria-label="Commit files"
        className="graph-scroll h-[32%] shrink-0 overflow-auto border-b bg-sidebar/50 py-1 sm:h-auto sm:w-[var(--pane-size,clamp(14rem,26%,23rem))] sm:max-w-[60%] sm:border-r sm:border-b-0"
      >
        <FileTree counts={counts} entries={entries} selected={selected} onSelect={onSelect} />
        {truncated && <p className="p-2 text-xs text-muted-foreground">Some files aren’t shown.</p>}
      </ResizablePane>
      <div className="graph-scroll min-h-0 min-w-0 flex-1 overflow-auto p-2" key={selected}>
        {children}
      </div>
    </div>
  );
}

export function FileTree({
  entries,
  counts,
  selected,
  onSelect,
  labelPrefix = "",
}: {
  entries: (Entry | string)[];
  counts?: ReadonlyMap<string, FileStat>;
  selected?: string;
  onSelect: (path: string) => void;
  labelPrefix?: string;
}) {
  const root = useMemo(() => organize(entries), [entries]);
  const [closed, setClosed] = useState(new Set<string>());
  function toggle(path: string) {
    setClosed((prev) => {
      const next = new Set(prev);
      if (!next.delete(path)) {
        next.add(path);
      }
      return next;
    });
  }
  function renderFolder(dir: Directory, prefix = "", depth = 0): ReactNode {
    return (
      <ul className={depth ? "ml-[15px] border-l border-border pl-0.5" : ""}>
        {Array.from(dir.folders, ([name, folder]) => {
          const path = prefix + name;
          const open = !closed.has(path);
          return (
            <li key={path}>
              <Button
                variant="ghost"
                size="sm"
                className="h-7 w-full justify-start gap-1 rounded-none text-xs"
                aria-label={path}
                aria-expanded={open}
                onClick={() => toggle(path)}
              >
                <ChevronRight className={open ? "rotate-90" : undefined} />
                <FolderIcon open={open} />
                <span className="truncate">{name}</span>
              </Button>
              {open && renderFolder(folder, path + "/", depth + 1)}
            </li>
          );
        })}
        {dir.files.map(({ path, status }) => {
          const stat = counts?.get(path);
          return (
            <li key={path}>
              <Button
                variant="ghost"
                size="sm"
                className="h-7 w-full justify-start gap-1.5 rounded-none pl-6 text-xs aria-pressed:bg-primary/10"
                aria-label={labelPrefix + path}
                aria-current={path === selected || undefined}
                aria-pressed={path === selected}
                title={path}
                onClick={() => onSelect(path)}
              >
                <FileIcon path={path} />
                <span className="min-w-0 flex-1 truncate text-left">{path.slice(prefix.length)}</span>
                {stat && (stat.insertions || stat.deletions) ? (
                  <LineCounts stat={stat} />
                ) : (
                  status && (
                    <span title={status} className={"ml-auto font-mono " + statusColors[status]}>
                      {status[0].toUpperCase()}
                    </span>
                  )
                )}
              </Button>
            </li>
          );
        })}
      </ul>
    );
  }
  return renderFolder(root);
}
