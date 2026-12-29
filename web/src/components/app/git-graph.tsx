import { LineCounts } from "./line-counts";
import { SourceCode } from "./source-code";
import { isMarkdown, MarkdownPreview } from "./markdown-preview";
import { Button } from "@/components/ui/button";
import { InlineAlert } from "@/components/ui/alert";
import { useMemo, useState } from "react";
import { Cloud, GitBranch } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { BranchTooltip } from "./branch-tooltip";
import { CommitFiles } from "./commit-files";
import { Tabs, TabsList, TabsContent, TabsTrigger } from "@/components/ui/tabs";
import { usePaneSize } from "@/components/ui/resizable";
import { FileDiff } from "./file-diff";
import { imageUrl, useResource, type Read } from "./resource";
import type { Graph, Commit, Tree, File, Changes } from "@/api/generated/git";

const colors = Array.from({ length: 8 }, (_, i) => "var(--git-lane-" + (i + 1) + ")");

// Git returns children before parents. Reserve a lane until its commit appears.
function layout(commits: Graph["commits"]) {
  let lanes: string[] = [];
  const ink = new Map<string, string>();
  let nextColor = 0;
  function color(sha: string) {
    if (!ink.has(sha)) {
      ink.set(sha, colors[nextColor++ % colors.length]);
    }
    return ink.get(sha);
  }
  return commits.map((commit) => {
    if (!lanes.includes(commit.sha)) {
      lanes.push(commit.sha);
    }
    const lane = lanes.indexOf(commit.sha);
    const stroke = color(commit.sha);
    const next = lanes.filter((sha) => sha !== commit.sha);
    const parents = commit.parents ?? [];
    if (parents[0] && !ink.has(parents[0]) && stroke) {
      ink.set(parents[0], stroke);
    }
    next.splice(lane, 0, ...parents.filter((sha) => !next.includes(sha)));
    const edges = lanes.flatMap((sha, from) =>
      (sha === commit.sha ? parents : [sha]).map((target, i) => ({ from, to: next.indexOf(target), stroke: color(i ? target : sha) })),
    );
    lanes = next;
    return { commit, lane, edges, stroke };
  });
}
function x(lane: number) {
  return 16 + lane * 14;
}

export function GitGraph({ graph, read }: { graph: Graph; read: Read }) {
  const [selection, select] = useState("");
  const [chosen, resize] = usePaneSize("graph-history");
  const height = Math.max(20, Math.min(80, chosen ?? 55));
  const commits = graph.commits ?? [];
  const current = commits.find((c) => c.sha === selection) ?? commits[0];
  const rows = useMemo(() => layout(graph.commits ?? []), [graph.commits]);
  if (!current) {
    return <p className="p-4">No commits yet</p>;
  }
  const width = Math.max(80, x(Math.max(...rows.map((row) => row.lane))) + 16);
  const columns = { gridTemplateColumns: width + "px minmax(324px,1fr) 138px 142px 82px" };
  const bound = (n: number) => resize(Math.max(20, Math.min(80, Math.round(n))));
  return (
    <div className="flex h-full min-h-0 min-w-0 flex-col overflow-hidden bg-background text-[13px]">
      <section aria-label="Commit history" tabIndex={0} style={{ height: height + "%" }} className="graph-scroll shrink-0 overflow-auto">
        <div style={{ minWidth: width + 686 }}>
          <div
            className="sticky top-0 z-10 grid h-7 items-center border-b bg-muted text-xs font-medium text-muted-foreground [&>span]:border-r [&>span]:px-2"
            style={columns}
          >
            {["Graph", "Description", "Author", "Date", "SHA"].map((title) => (
              <span key={title}>{title}</span>
            ))}
          </div>
          <ol aria-label="Git graph">
            {rows.map(({ commit, lane, edges, stroke }, index) => {
              const refs = graph.branches?.filter((b) => b.sha === commit.sha) ?? [];
              const selected = current.sha === commit.sha;
              return (
                <li key={commit.sha}>
                  <button
                    type="button"
                    style={columns}
                    aria-label={[...refs.map((ref) => ref.name), commit.message, commit.sha.slice(0, 7)].join(" · ")}
                    aria-pressed={selected}
                    tabIndex={selected ? 0 : -1}
                    onClick={() => select(commit.sha)}
                    onKeyDown={(event) => {
                      const target =
                        event.key === "ArrowDown"
                          ? index + 1
                          : event.key === "ArrowUp"
                            ? index - 1
                            : event.key === "Home"
                              ? 0
                              : event.key === "End"
                                ? rows.length - 1
                                : null;
                      if (target === null) {
                        return;
                      }
                      event.preventDefault();
                      if (rows[target]) {
                        select(rows[target].commit.sha);
                        event.currentTarget.closest("ol")?.querySelectorAll("button")[target]?.focus();
                      }
                    }}
                    className="group/commit grid h-7 w-full scroll-mt-7 items-center text-left hover:bg-muted/70 focus-visible:outline-1 focus-visible:-outline-offset-1 aria-pressed:bg-primary/15"
                  >
                    <svg aria-hidden="true" width={width} height="28" className="pointer-events-none overflow-visible">
                      {index + 1 < rows.length &&
                        edges.map(({ from, to, stroke: line }, i) => (
                          <path
                            key={i}
                            d={`M${x(from)} 14 C${x(from)} 32 ${x(to)} 24 ${x(to)} 42`}
                            stroke={line}
                            strokeWidth={1.8}
                            fill="none"
                          />
                        ))}
                      <circle
                        cx={x(lane)}
                        cy={14}
                        r={4}
                        stroke={stroke}
                        strokeWidth={2}
                        fill={commit.parents?.length > 1 ? "var(--background)" : stroke}
                      />
                    </svg>
                    <span className="flex min-w-0 items-center gap-1.5 px-2">
                      {refs.slice(0, 2).map((ref) => (
                        <BranchTooltip key={String(ref.remote) + ref.name} branch={ref.name}>
                          <Badge
                            variant="outline"
                            className="gap-1.5 rounded-md px-1.5 font-semibold"
                            style={{
                              maxWidth: refs.length === 1 ? "65%" : "38%",
                              backgroundColor: "color-mix(in srgb, " + stroke + " 12%, var(--background))",
                              borderColor: "color-mix(in srgb, " + stroke + " 32%, var(--background))",
                            }}
                          >
                            {ref.remote ? (
                              <Cloud aria-hidden="true" style={{ color: stroke }} />
                            ) : (
                              <GitBranch aria-hidden="true" style={{ color: stroke }} />
                            )}
                            <span className="truncate">{ref.name}</span>
                          </Badge>
                        </BranchTooltip>
                      ))}
                      {refs.length > 2 && (
                        <span
                          title={refs
                            .slice(2)
                            .map((b) => b.name)
                            .join(", ")}
                        >
                          +{refs.length - 2}
                        </span>
                      )}
                      <span className="truncate" title={commit.message}>
                        {commit.message.split("\n")[0]}
                      </span>
                    </span>
                    <span className="truncate px-2 text-muted-foreground group-aria-pressed/commit:text-foreground">{commit.author}</span>
                    <time
                      className="truncate px-2 text-xs text-muted-foreground tabular-nums group-aria-pressed/commit:text-foreground"
                      dateTime={commit.at}
                    >
                      {commit.at.slice(0, 16).replace("T", " ")}
                    </time>
                    <code className="px-2 text-xs text-muted-foreground group-aria-pressed/commit:text-foreground">
                      {commit.sha.startsWith("wip:") ? "WIP" : commit.sha.slice(0, 7)}
                    </code>
                  </button>
                </li>
              );
            })}
          </ol>
          {graph.truncated && <p className="p-2 text-xs text-muted-foreground">Older commits aren’t shown.</p>}
        </div>
      </section>
      <div
        role="separator"
        tabIndex={0}
        aria-label="History height"
        title="Drag to resize, double-click to reset"
        onDoubleClick={() => resize(null)}
        aria-orientation="horizontal"
        aria-valuemin={20}
        aria-valuemax={80}
        aria-valuenow={height}
        className="h-1.5 shrink-0 cursor-row-resize touch-none border-y bg-muted hover:bg-primary/40 focus-visible:bg-primary"
        onPointerDown={(e) => e.currentTarget.setPointerCapture(e.pointerId)}
        onPointerMove={(e) => {
          const box = e.currentTarget.parentElement?.getBoundingClientRect();
          if (box && e.currentTarget.hasPointerCapture(e.pointerId)) {
            bound(((e.clientY - box.top) * 100) / box.height);
          }
        }}
        onKeyDown={(e) => {
          if (e.key === "ArrowUp" || e.key === "ArrowDown") {
            e.preventDefault();
            bound(height + (e.key === "ArrowUp" ? -5 : 5));
          }
        }}
      />
      <CommitDetail read={read} repoId={graph.repoId} commit={current} />
    </div>
  );
}

type RepositoryView = { read: Read; path: string };

export function CommitDetail({
  read,
  repoId,
  commit,
  initial = "Commit",
}: {
  read: Read;
  repoId: string;
  commit: Commit;
  initial?: "Commit" | "Changes" | "File tree";
}) {
  const path = commit.sha.startsWith("wip:")
    ? "checkouts/" + encodeURIComponent(commit.sha.slice(4))
    : "repos/" + encodeURIComponent(repoId) + "/commits/" + encodeURIComponent(commit.sha);
  const [activeTab, setTab] = useState<string>(initial === "File tree" ? "files" : initial);
  const changes = useResource<Changes>(read, activeTab === "Changes" ? path + "/changes" : "", 0);
  const total = changes.data?.total;
  return (
    <Tabs value={activeTab} onValueChange={setTab} className="min-h-0 flex-1 gap-0 overflow-hidden">
      <TabsList variant="line" className="w-full shrink-0 justify-start border-b px-3" aria-label="Commit details">
        {["Commit", "Changes", "File tree"].map((tab) => (
          <TabsTrigger className="flex-none px-3" key={tab} value={tab === "File tree" ? "files" : tab}>
            {tab}
            {tab === "Changes" && total && (
              <span aria-hidden="true" className="text-xs tabular-nums text-muted-foreground">
                {total.changed}
              </span>
            )}
          </TabsTrigger>
        ))}
        {total && (
          <span className="ml-auto mr-1 flex" title="Total line changes">
            <LineCounts stat={total} />
          </span>
        )}
      </TabsList>
      <TabsContent value="Changes" className="min-h-0 overflow-hidden">
        <CommitChanges key={path} changes={changes} imageSource={(blob) => imageUrl(repoId, blob)} />
      </TabsContent>
      <TabsContent value="files" className="min-h-0 overflow-hidden">
        <FileViewer key={path} path={path} read={read} />
      </TabsContent>
      <TabsContent value="Commit" className="graph-scroll min-h-0 flex flex-col gap-3 overflow-auto p-4">
        <h2 className="text-sm font-semibold wrap-anywhere">{commit.message}</h2>
        <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-1 wrap-anywhere [&_dt]:text-muted-foreground">
          <dt>Author</dt>
          <dd>{commit.author}</dd>
          <dt>Date</dt>
          <dd>
            <time dateTime={commit.at}>{commit.at.slice(0, 10)}</time>
          </dd>
          <dt>Commit</dt>
          <dd className="font-mono text-xs">{commit.sha}</dd>
          {!!commit.parents?.length && (
            <>
              <dt>Parents</dt>
              <dd className="font-mono text-xs">{commit.parents.join(", ")}</dd>
            </>
          )}
        </dl>
      </TabsContent>
    </Tabs>
  );
}

function CommitChanges({
  changes,
  imageSource,
}: {
  changes: ReturnType<typeof useResource<Changes>>;
  imageSource: (blob: string) => string;
}) {
  const [picked, pick] = useState("");
  const counts = useMemo(() => new Map(changes.data?.stats?.map((stat) => [stat.path, stat])), [changes.data]);
  if (changes.loading) {
    return <p>Loading changes…</p>;
  }
  if (!changes.data) {
    return <InlineAlert>Couldn’t load changes.</InlineAlert>;
  }
  if (!changes.data.files?.length) {
    return <p>No changes</p>;
  }
  const files = changes.data.files;
  const file = files.find((item) => item.path === picked) ?? files[0];
  return (
    <CommitFiles counts={counts} entries={files} selected={file.path} onSelect={pick} truncated={changes.data.truncated}>
      <FileDiff key={file.path} stat={counts.get(file.path)} file={file} initial wrap imageSource={imageSource} />
    </CommitFiles>
  );
}

export function FileViewer({ read, path }: RepositoryView) {
  const tree = useResource<Tree>(read, path + "/tree", 0);
  const [picked, pick] = useState("");
  const [source, setSource] = useState(false);
  const files = tree.data?.paths ?? [];
  const file = files.includes(picked) ? picked : files[0];
  const content = useResource<File>(read, file ? path + "/files/" + file.split("/").map(encodeURIComponent).join("/") : "", 0);
  if (tree.loading) {
    return <p>Loading files…</p>;
  }
  if (!tree.data) {
    return <InlineAlert>Couldn’t load files.</InlineAlert>;
  }
  if (!file) {
    return <p>No files</p>;
  }
  return (
    <CommitFiles entries={files} selected={file} onSelect={pick} truncated={tree.data.truncated}>
      <section aria-label="File contents" className="min-w-0 rounded-lg border">
        <div className="flex h-9 items-center gap-2 border-b bg-muted/40 px-3">
          <h3 className="min-w-0 flex-1 truncate text-xs font-medium" title={file}>
            {file}
          </h3>
          {isMarkdown(file) && !!content.data?.lines?.length && (
            <Button size="xs" variant="ghost" onClick={() => setSource(!source)}>
              {source ? "Show preview" : "Show source"}
            </Button>
          )}
        </div>
        <div className="text-xs">
          {content.loading ? (
            "Loading file…"
          ) : !content.data?.lines ? (
            "File unavailable"
          ) : content.data.lines.length && isMarkdown(file) && !source ? (
            <MarkdownPreview lines={content.data.lines} />
          ) : content.data.lines.length ? (
            <SourceCode path={file} lines={content.data.lines} />
          ) : (
            "Empty file"
          )}
        </div>
      </section>
    </CommitFiles>
  );
}
