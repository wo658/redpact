import { InlineAlert } from "@/components/ui/alert";
// Adapted from ln-dev7/circle components/common/reviews/review-diff.tsx (MIT, licenses/circle.txt).
import { Input } from "@/components/ui/input";
import { ResizablePane } from "@/components/ui/resizable";
import { Popover } from "radix-ui";
import { FileTree } from "./commit-files";
import { Check, GitCommitHorizontal, ListFilter, Search } from "lucide-react";
import { useMemo, useState, useRef } from "react";
import type { Changes, FileStat } from "@/api/generated/git";
import type { Commit } from "@/api/generated/report";
import { LineCounts } from "./line-counts";
import { FileDiff } from "./file-diff";

export function ReviewDiff({
  changes,
  filePath,
  commits,
  stats,
  imageSource,
}: {
  changes: { data?: Changes | null; loading: boolean; failed?: boolean };
  filePath: string;
  commits: Commit[];
  stats: FileStat[];
  imageSource?: (blob: string) => string;
}) {
  const [query, setQuery] = useState("");
  const [selected, setSelected] = useState(filePath);

  const [showFiles, setShowFiles] = useState(true);
  const list = useRef<HTMLDivElement>(null);
  const fileStats = changes.data?.stats ?? stats;
  const counts = useMemo(() => new Map(fileStats.map((stat) => [stat.path, stat])), [fileStats]);
  const files = useMemo(() => {
    const items = (changes.data?.files ?? []).filter((file) => file.path.toLowerCase().includes(query.trim().toLowerCase()));
    const first = items.find((f) => f.path === filePath);
    return first ? [first, ...items.filter((f) => f !== first)] : items;
  }, [changes.data, filePath, query]);
  const active = files.find((file) => file.path === selected) ?? files[0];
  function jump(path: string) {
    setSelected(path);
    const node = list.current?.children[files.findIndex((file) => file.path === path)];
    const toggle = node?.querySelector<HTMLButtonElement>("button[aria-expanded]");
    if (toggle?.getAttribute("aria-expanded") === "false") {
      toggle.click();
    }
    node?.scrollIntoView?.({ block: "start" });
  }
  if (changes.failed) {
    return <InlineAlert>Couldn’t load changes.</InlineAlert>;
  }
  if (changes.loading || !changes.data?.files?.length) {
    return (
      <p className="p-4">
        {changes.loading ? "Loading changes…" : changes.data?.truncated ? "Showing part of the changes." : "No changes"}
      </p>
    );
  }
  const total = changes.data.total;
  return (
    <div className="@container flex h-full flex-col overflow-hidden">
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b px-3 py-2">
        <div className="flex items-center gap-1.5 text-xs">
          <button
            aria-pressed={showFiles}
            onClick={() => setShowFiles(!showFiles)}
            className="inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 font-medium aria-pressed:bg-accent"
          >
            <ListFilter className="size-3.5" />
            Files
            <span className="text-muted-foreground">
              {files.length}
              {total && total.changed !== files.length && ` of ${total.changed}`}
            </span>
          </button>
          <Popover.Root>
            <Popover.Trigger asChild>
              <button className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md border text-muted-foreground hover:bg-accent/50 transition-colors">
                <GitCommitHorizontal className="size-3.5" />
                Commits
                <span>{commits.length}</span>
              </button>
            </Popover.Trigger>
            <Popover.Portal>
              <Popover.Content
                align="start"
                sideOffset={6}
                collisionPadding={12}
                className="z-50 w-96 max-w-[90vw] max-h-[60vh] overflow-auto rounded-lg border bg-popover text-popover-foreground shadow-md text-sm"
              >
                <div className="flex items-center justify-between px-3 py-2 border-b">
                  <span className="font-medium">All commits</span>
                  <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
                    <Check className="size-3.5" />
                    {commits.length} commits
                  </span>
                </div>
                {commits.map((commit) => (
                  <div key={commit.sha} className="flex items-center gap-2 px-3 py-2 border-b last:border-b-0 text-xs">
                    <span className="font-mono text-muted-foreground">{commit.sha.slice(0, 7)}</span>
                    <span className="flex-1 truncate">{commit.message}</span>
                    <span className="text-muted-foreground max-w-20 truncate">{commit.author}</span>
                  </div>
                ))}
              </Popover.Content>
            </Popover.Portal>
          </Popover.Root>
        </div>
        <div className="ml-auto flex min-w-0 items-center gap-3">
          {total && (
            <span className="flex" title="Total line changes">
              <LineCounts stat={total} />
            </span>
          )}
          <div className="relative min-w-0 max-w-52">
            <Search className="absolute left-2 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
            <Input
              type="search"
              aria-label="Filter files"
              placeholder="Filter files…"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              className="h-7 pl-7 text-xs md:text-xs"
            />
          </div>
        </div>
      </div>
      {changes.data.truncated && <p className="px-4 py-1 text-xs">Showing part of the changes.</p>}
      {!files.length ? (
        <p className="p-4 text-muted-foreground">No matching files</p>
      ) : (
        <div className="flex min-h-0 flex-1 flex-col overflow-hidden @min-[600px]:flex-row">
          {showFiles && (
            <ResizablePane
              as="nav"
              name="diff-files"
              label="File list width"
              edge="right"
              min={140}
              max={720}
              handleClassName="hidden @min-[600px]:block"
              aria-label="Changed files"
              className="flex max-h-36 shrink-0 flex-col gap-0.5 overflow-y-auto border-b p-2 @min-[600px]:max-h-none @min-[600px]:w-[var(--pane-size,min(28%,16rem))] @min-[600px]:max-w-[60%] @min-[600px]:border-r @min-[600px]:border-b-0"
            >
              <FileTree counts={counts} key={query} entries={files} selected={active?.path} onSelect={jump} labelPrefix="Show " />
            </ResizablePane>
          )}
          <div ref={list} className="min-w-0 flex-1 space-y-4 overflow-y-auto p-3 @min-[820px]:p-5">
            {files.map((file, i) => (
              <FileDiff
                key={file.path}
                file={file}
                initial={i === 0 || (i < 10 && (file.old?.length ?? 0) + (file.new?.length ?? 0) < 500)}
                stat={counts.get(file.path)}
                imageSource={imageSource}
              />
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
