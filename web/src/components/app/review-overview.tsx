import { BranchTooltip } from "./branch-tooltip";
import { FileIcon } from "./file-icon";
import { InlineAlert } from "@/components/ui/alert";
import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { ResizablePane } from "@/components/ui/resizable";
import { Button } from "@/components/ui/button";
import { localUrl } from "@/lib/local-url";
import { Spinner } from "@/components/ui/spinner";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
} from "@/components/ui/dropdown-menu";
import { ReportMarkdown } from "./report-markdown";
import { ReportDocument } from "./report-document";
import { ConflictResolution } from "./conflict-resolution";
import type { Stack, WorktreeApp } from "@/api/generated/checkout";
import { errorCode, useResource, type Read } from "./resource";
import type { View } from "@/api/generated/report";
import type { StatusAnswer } from "@/api/generated/api";

import {
  ChevronDown,
  Copy,
  ArrowLeft,
  ArrowUpRight,
  FlaskConical,
  CircleDashed,
  CircleCheck,
  CircleX,
  Clock3,
  GitMerge,
  GitPullRequest,
} from "lucide-react";

import { CommitHistory } from "@/components/work/commit-history";
import { type Tree, label } from "./navigation";

const statusIcons: Record<string, typeof CircleCheck> = {
  Merged: GitMerge,
  "PR open": GitPullRequest,
  Ready: CircleCheck,
  Blocked: CircleX,
  "Merge failed": CircleX,
  Stale: Clock3,
};

type Session = Pick<StatusAnswer, "services" | "stoppedServices" | "warning">;

type ReportView = Pick<View, "summary" | "version"> &
  Partial<Pick<View, "state" | "versions" | "changeRequests" | "resolutions">> & { facts: Pick<View["facts"], "files" | "commits"> };

export function ReviewOverview({
  projectId,
  revision,
  read,
  onVersionChange,
  selectedVersion,
  tree,
  view,
  title,
  base,
  statusLabel,
  tests,
  open,
  loading,
  failed,
  session,
  onStartServices,
  app,
  onApp,
}: {
  projectId?: string;
  revision?: number;
  read?: Read;
  selectedVersion?: number;
  onVersionChange?: (version: number) => void;
  tree: Tree;
  view?: ReportView | null;
  title: string;
  base: string;

  statusLabel?: string;
  tests: number;
  open: (name: "Tests" | "Diff", file?: string) => void;
  loading: boolean;
  failed?: boolean;
  /** session is the worktree's status, read for the services its session keeps. */
  session?: Session;
  /** onStartServices starts the stopped services and has the status read again. */
  onStartServices?: () => Promise<unknown>;
  /** app is the repository's app run from this worktree's files. */
  app?: WorktreeApp;
  /** onApp starts or stops the app and has it read again; starting a running one takes the files as they are now. */
  onApp?: (verb: "start" | "stop") => Promise<unknown>;
}) {
  const [version, setVersion] = useState(selectedVersion);
  const older = view?.versions?.find((item) => item.version === version && item.version < view.version);
  const author = view?.facts.commits?.[0]?.author;
  const subject = title || tree.title || label(tree);
  const prefix = /^(feat|fix|chore|docs|refactor|test|perf|build|ci|style|revert)(?=[: /(])/.exec(subject)?.[0];
  const StatusIcon = statusIcons[statusLabel ?? ""] ?? CircleDashed;
  return (
    <section
      aria-label="Work report"
      className="mx-auto flex max-w-6xl flex-col gap-8 px-5 py-6 @min-[640px]:flex-row @min-[640px]:gap-0 @min-[720px]:px-8 @min-[840px]:px-12 @min-[840px]:py-9"
    >
      <div className="min-w-0 @min-[640px]:flex-1">
        <div className="flex items-start justify-between gap-3">
          <h1 className="min-w-0 text-2xl leading-tight font-semibold tracking-tight wrap-anywhere">
            {prefix && <span className="text-muted-foreground">{prefix}</span>}
            {subject.slice(prefix?.length ?? 0)}
          </h1>
          {!!view?.summary && !!view.versions && view.versions.length > 1 && (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label="Report version"
                  aria-description={"Version " + (older?.version ?? view.version)}
                  className="gap-1 px-2 text-muted-foreground tabular-nums"
                >
                  v{older?.version ?? view.version}
                  <ChevronDown className="size-3.5" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" aria-label="Report versions" className="w-52 rounded-md">
                <DropdownMenuRadioGroup
                  value={String(older?.version ?? view.version)}
                  onValueChange={(value) => {
                    const next = Number(value);
                    setVersion(next);
                    onVersionChange?.(next);
                  }}
                >
                  {view.versions.toReversed().map((item) => (
                    <DropdownMenuRadioItem key={item.version} indicator="dot" value={String(item.version)}>
                      <span className="font-medium tabular-nums">v{item.version}</span>
                      <time className="text-xs text-muted-foreground" dateTime={item.submittedAt}>
                        {new Date(item.submittedAt).toLocaleDateString("en-US", { month: "short", day: "numeric", year: "numeric" })}
                      </time>
                      {item.version === view.version && <span className="ml-auto text-xs text-muted-foreground">Latest</span>}
                    </DropdownMenuRadioItem>
                  ))}
                </DropdownMenuRadioGroup>
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </div>
        <div className="mt-2 flex min-h-6 flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
          {author && (
            <>
              <span className="inline-flex items-center gap-1.5 font-medium text-foreground">
                <span aria-hidden="true" className="size-4 rounded-full bg-success" />
                {author}
              </span>
              <span aria-hidden="true">·</span>
            </>
          )}
          <div role="group" aria-label="Branch comparison" className="inline-flex min-w-0 max-w-full items-center gap-1.5 font-mono">
            {base && (
              <>
                <span className="sr-only">Base branch</span>
                <code title={base} className="max-w-[38%] truncate">
                  {base}
                </code>
                <ArrowLeft aria-hidden="true" className="size-3 shrink-0 opacity-60" />
              </>
            )}
            <BranchTooltip branch={label(tree)}>
              <code className="truncate">{label(tree)}</code>
            </BranchTooltip>
          </div>
        </div>
        {older && <p className="mt-3 text-xs text-muted-foreground">Earlier summary · Status and files reflect the current worktree.</p>}
        {read && !older && !!view?.resolutions?.length && (
          <div className="mt-6 flex flex-col gap-6">
            {view.resolutions.map((one) => (
              <ConflictResolution key={one.commit} resolution={one} repoId={tree.repoId} read={read} open={view.state === "review"} />
            ))}
          </div>
        )}
        <div className="mt-6">
          <div className="text-[15px] leading-6">
            {older ? (
              <p className="whitespace-pre-wrap wrap-anywhere">{older.summary || "This summary wasn’t recorded."}</p>
            ) : view?.summary ? (
              <Report view={view} hasTitle={!!title} tree={tree} read={view.state === "merged" ? undefined : read} open={open} />
            ) : failed ? (
              <InlineAlert>Couldn’t load the report.</InlineAlert>
            ) : loading ? (
              "Loading report…"
            ) : (
              "No report yet"
            )}
          </div>

          <section className="mt-8 flex flex-col gap-4 text-sm">
            <div className="flex items-center gap-2 text-muted-foreground">
              <h2 className="font-medium">Activity</h2>
              {tree.report?.submittedAt && (
                <time className="text-xs" dateTime={tree.report.submittedAt}>
                  {new Date(tree.report.submittedAt).toLocaleDateString("en-US", { month: "short", day: "numeric", year: "numeric" })}
                </time>
              )}
            </div>
            {view?.changeRequests?.toReversed().map((req) => (
              <div key={req.id} className="flex flex-col gap-1 border-l-2 pl-3">
                <span className="text-xs font-medium text-muted-foreground">
                  {req.open ? "Changes requested" : req.answeredBy ? "Answered in v" + req.answeredBy : "Closed"}
                  {req.version ? " · v" + req.version : ""}
                </span>
                <p className="whitespace-pre-wrap wrap-anywhere">{req.body}</p>
              </div>
            ))}
            <CommitHistory commits={view?.facts.commits ?? []} />
          </section>
        </div>
      </div>
      <ResizablePane
        as="aside"
        name="overview-details"
        label="Details width"
        edge="left"
        min={180}
        max={560}
        handleClassName="mx-3 hidden @min-[640px]:block @min-[840px]:mx-6"
        className="flex min-w-0 flex-col gap-7 pt-1 text-[13px] @min-[640px]:w-[var(--pane-size,max(180px,25%))] @min-[640px]:max-w-[50%] @min-[640px]:shrink-0"
      >
        <section>
          <h2 className="mb-3 font-medium text-muted-foreground">Status</h2>

          <span role="status" className="flex items-center gap-2 font-medium">
            <StatusIcon
              className={
                statusLabel === "Ready"
                  ? "size-4 text-success"
                  : statusLabel === "Blocked"
                    ? "size-4 text-destructive"
                    : "size-4 text-muted-foreground"
              }
            />
            {statusLabel ?? "No verdict"}
          </span>
        </section>
        {app?.declared && <AppSection app={app} onApp={onApp} />}
        {read && projectId && <TestApps read={read} projectId={projectId} checkoutId={tree.checkoutId} revision={revision ?? 0} />}
        <button onClick={() => open("Tests")} className="flex w-full items-center gap-2 rounded-md text-sm font-medium hover:text-primary">
          <FlaskConical className="size-4 text-muted-foreground" />
          View tests<span className="ml-auto tabular-nums text-muted-foreground">{tests}</span>
          <ArrowUpRight className="size-3.5 text-muted-foreground" />
        </button>
        {session && <SessionServices session={session} onStart={onStartServices} />}
        {view?.state === "merged" && !tree.files?.length && view.facts.files.changed > 0 ? (
          <section>
            <h2 className="mb-2 font-medium text-muted-foreground">Files changed</h2>
            <div className="flex gap-2 tabular-nums">
              {view.facts.files.changed}
              <span className="text-success">+{view.facts.files.insertions}</span>
              <span className="text-destructive">−{view.facts.files.deletions}</span>
            </div>
          </section>
        ) : (
          <FilesPanel tree={tree} count={view?.facts.files.changed} open={open} />
        )}
      </ResizablePane>
    </section>
  );
}
const startErrors: Record<string, string> = {
  busy: "This worktree is in use. Try again in a moment.",
  docker_unavailable: "Docker isn’t reachable.",
};

// A browser cannot show these; their links open the app this machine has for
// them, such as a database client. Any other port is taken for a web server.
const schemes: Record<number, string> = { 3306: "mysql", 5432: "postgresql", 6379: "redis", 27017: "mongodb" };

// serviceUrl is where clicking a published address leads.
function serviceUrl(port: number, address: string) {
  return schemes[port] ? schemes[port] + "://" + address : localUrl("http://" + address);
}

function ServiceAddress({ port, address }: { port: number; address: string }) {
  return (
    <span className="group flex h-5 items-center gap-1.5 pl-3 font-mono text-muted-foreground">
      <span>{port}</span>
      <span aria-hidden="true">→</span>
      <a
        href={serviceUrl(port, address)}
        target={schemes[port] ? undefined : "_blank"}
        rel="noreferrer"
        title={address}
        className="truncate text-foreground hover:text-primary hover:underline"
      >
        {address}
      </a>
      <Button
        variant="ghost"
        size="icon-xs"
        aria-label={"Copy " + address}
        className="size-5 shrink-0 opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
        onClick={() =>
          void navigator.clipboard.writeText(address).then(
            () => toast.success("Address copied."),
            () => toast.error("Couldn’t copy the address."),
          )
        }
      >
        <Copy />
      </Button>
    </span>
  );
}

// SessionServices lists the services the worktree's session keeps: a
// running one with each container port and the address it is published at,
// and those stopped for being idle, which one button starts again.
function SessionServices({ session, onStart }: { session: Session; onStart?: () => Promise<unknown> }) {
  const [starting, setStarting] = useState(false);
  // The status read before a start ended still says stopped, so the start
  // stays pending until the next one.
  const [outdated, setOutdated] = useState<Session>();
  const [error, setError] = useState("");
  const latest = useRef(session);
  useEffect(() => {
    latest.current = session;
  }, [session]);
  const running = session.services ?? {};
  const stopped = session.stoppedServices ?? [];
  const names = [...Object.keys(running), ...stopped].toSorted((a, b) => a.localeCompare(b));
  const pending = starting || outdated === session;
  async function start() {
    setStarting(true);
    setError("");
    try {
      await onStart?.();
      setOutdated(latest.current);
    } catch (e) {
      setError(startErrors[errorCode(e)] ?? "Couldn’t start every service.");
    } finally {
      setStarting(false);
    }
  }
  return (
    <section aria-label="Services">
      <div className="mb-2 flex h-6 items-center justify-between gap-2">
        <h2 className="font-medium text-muted-foreground">Services</h2>
        {!!stopped.length && onStart && (
          <Button variant="outline" size="xs" disabled={pending} onClick={() => void start()}>
            {pending && <Spinner aria-hidden="true" />}
            {pending ? "Starting…" : "Start"}
          </Button>
        )}
      </div>
      {session.warning ? (
        <p className="text-xs text-muted-foreground">Couldn’t list services.</p>
      ) : !names.length ? (
        <p className="text-xs text-muted-foreground">None running</p>
      ) : (
        <ul className="flex flex-col gap-2 text-xs">
          {names.map((name) =>
            running[name] ? (
              <li key={name} className="flex flex-col gap-0.5">
                <span className="flex items-center gap-1.5 font-medium">
                  <span aria-hidden="true" className="size-1.5 rounded-full bg-success" />
                  {name}
                </span>
                {Object.entries(running[name])
                  .toSorted(([a], [b]) => Number(a) - Number(b))
                  .map(([port, address]) => (
                    <ServiceAddress key={port} port={Number(port)} address={address} />
                  ))}
              </li>
            ) : (
              <li key={name} className="flex items-center gap-1.5 text-muted-foreground">
                <span aria-hidden="true" className="size-1.5 rounded-full border border-current" />
                <span className="font-medium">{name}</span>
                <span className="ml-auto">Stopped</span>
              </li>
            ),
          )}
        </ul>
      )}
      {error && (
        <p role="alert" className="mt-2 text-xs text-destructive">
          {error}
        </p>
      )}
    </section>
  );
}
// Use the shortest unique suffix, so index files remain distinguishable in a narrow pane.
function fileLabels(files: Tree["files"]) {
  const counts = new Map<string, number>();
  const paths = files?.map(({ path }) => path.split("/")) ?? [];
  for (const parts of paths) {
    for (let n = 1; n <= parts.length; n++) {
      const suffix = parts.slice(-n).join("/");
      counts.set(suffix, (counts.get(suffix) ?? 0) + 1);
    }
  }
  return paths.map((parts) => {
    let n = 1;
    while (n < parts.length && counts.get(parts.slice(-n).join("/")) !== 1) {
      n++;
    }
    return parts.slice(-n).join("/");
  });
}
function FilesPanel({ tree, count, open }: { tree: Tree; count?: number; open: (name: "Diff", file?: string) => void }) {
  const labels = fileLabels(tree.files);
  return (
    <section>
      <h2 className="mb-2 font-medium text-muted-foreground">Files changed</h2>
      {!!tree.files?.length && count !== undefined && <span className="sr-only">{count} files</span>}
      {tree.files?.map((file, i) => (
        <button
          key={file.path}
          title={file.path}
          onClick={() => open("Diff", file.path)}
          className="flex w-full items-center gap-1.5 rounded-md py-1.5 text-xs hover:bg-accent"
        >
          <FileIcon path={file.path} />
          <span className="min-w-0 flex-1 truncate text-left">{labels[i]}</span>
          {file.insertions > 0 && <span className="text-success">+{file.insertions}</span>}
          {file.deletions > 0 && <span className="text-destructive">−{file.deletions}</span>}
        </button>
      ))}
      {!tree.files?.length && count === 0 ? (
        <p className="text-xs text-muted-foreground">No changes</p>
      ) : (
        <button onClick={() => open("Diff")} className="mt-2 text-xs text-muted-foreground hover:text-foreground hover:underline">
          {!tree.files?.length && count ? "View changes (" + count + ")" : "View changes"}
        </button>
      )}
    </section>
  );
}
export function ArchivedReport({ view }: { view: View }) {
  const { branch, base } = view.facts;
  const tree: Tree = {
    checkoutId: view.checkoutId,
    branch,
    base,
    repo: "",
    repoId: "",
    path: "",
    report: null,
    verdict: null,
    group: "done",
    run: null,
  };
  return (
    <section className="mx-auto max-w-4xl py-6">
      <h1 className="mb-2 text-2xl font-semibold">{branch || "Work report"}</h1>
      <p className="mb-6 text-muted-foreground">
        Merged{base && " into " + base} · v{view.version}
      </p>
      <Report view={view} tree={tree} hasTitle={false} open={() => {}} />
    </section>
  );
}

function Report({
  view,
  hasTitle,
  tree,
  read,
  open,
}: {
  view: ReportView;
  hasTitle: boolean;
  tree: Tree;
  read?: Read;
  open: (name: "Diff", path: string) => void;
}) {
  const { summary, version } = view;
  if (!summary) {
    return null;
  }
  return (
    <article className="flex flex-col gap-4">
      <div className="sr-only">
        <h2 className="font-medium">Work report · v{version}</h2>
      </div>
      {summary.stale && <p>The code changed after this report.</p>}
      {summary.format === "html" ? (
        <ReportDocument
          text={summary.text}
          version={version}
          state={view.state}
          facts={view.facts}
          tree={tree}
          read={view.state === "merged" ? undefined : read}
          open={open}
        />
      ) : summary.format === "markdown" ? (
        <ReportMarkdown text={hasTitle ? summary.text.trim().split("\n").slice(1).join("\n") : summary.text} />
      ) : (
        <div className="flex flex-col max-w-prose gap-3 leading-6 wrap-anywhere whitespace-pre-wrap">
          {(hasTitle ? summary.text.trim().split("\n").slice(1).join("\n") : summary.text)
            .trim()
            .split(/\n\n+/)
            .map((part, index) => (
              <p key={index}>{part}</p>
            ))}
        </div>
      )}
    </article>
  );
}

const appStates = { starting: "Starting", running: "Running", failed: "Failed", stopped: "Stopped" };

// AppSection starts the app from the worktree's files and links to it.
function AppSection({ app, onApp }: { app: WorktreeApp; onApp?: (verb: "start" | "stop") => Promise<unknown> }) {
  const [pending, setPending] = useState(false);
  const [error, setError] = useState(false);
  const on = app.state === "running" || app.state === "starting";
  async function ask(verb: "start" | "stop") {
    setPending(true);
    setError(false);
    try {
      await onApp?.(verb);
    } catch {
      setError(true);
    } finally {
      setPending(false);
    }
  }
  return (
    <section aria-label="App">
      <div className="mb-2 flex h-6 items-center gap-1">
        <h2 className="mr-auto font-medium text-muted-foreground">App</h2>
        {onApp && app.state === "running" && (
          <Button variant="ghost" size="xs" disabled={pending} onClick={() => void ask("start")}>
            Restart
          </Button>
        )}
        {onApp && (
          <Button variant="outline" size="xs" disabled={pending} onClick={() => void ask(on ? "stop" : "start")}>
            {on ? "Stop" : "Start"}
          </Button>
        )}
      </div>
      <p className="flex items-center gap-1.5 text-xs">
        {app.state === "starting" ? (
          <Spinner aria-hidden="true" className="size-3" />
        ) : (
          <span
            aria-hidden="true"
            className={"size-1.5 rounded-full " + (app.state === "running" ? "bg-success" : "border border-current text-muted-foreground")}
          />
        )}
        <span className={app.state === "running" ? "font-medium" : "text-muted-foreground"}>{appStates[app.state]}</span>
      </p>
      {app.url && (
        <a
          className="mt-1 inline-flex items-center gap-1 font-mono text-xs text-primary hover:underline"
          href={localUrl(app.url)}
          target="_blank"
          rel="noreferrer"
        >
          {app.url.replace("http://", "")}
          <ArrowUpRight className="size-3.5" />
        </a>
      )}
      {app.detail && <pre className="mt-2 max-h-40 overflow-auto text-xs whitespace-pre-wrap text-destructive">{app.detail}</pre>}
      {error && (
        <p role="alert" className="mt-2 text-xs text-destructive">
          Couldn’t reach the runtime.
        </p>
      )}
    </section>
  );
}

// TestApps lists the apps a test run started for the worktree, while it runs.
function TestApps({ read, projectId, checkoutId, revision }: { read: Read; projectId: string; checkoutId: string; revision: number }) {
  const stack = useResource<Stack>(read, "projects/" + encodeURIComponent(projectId) + "/stack", revision);
  const apps = stack.data?.services?.flatMap((service) =>
    service.kind === "app"
      ? (service.instances ?? [])
          .filter((instance) => instance.checkoutId === checkoutId && !instance.base && !instance.commit)
          .map((instance) => ({ ...instance, name: service.name }))
      : [],
  );
  if (!apps?.length) {
    return null;
  }
  return (
    <section>
      <h2 className="mb-2 font-medium text-muted-foreground">Test apps</h2>
      {apps.map(({ name, state, host, ports, startedAt }) => {
        const running = state === "running";
        const port = ports?.[0];
        const address =
          running &&
          (host === "127.0.0.1" || host === "localhost" || host === "[::1]") &&
          port &&
          Number.isInteger(port) &&
          port > 0 &&
          port <= 65535
            ? host + ":" + port
            : undefined;
        return (
          <div className="mb-2" key={name + startedAt + port}>
            <div className="flex items-center gap-2">
              <span className={running ? "size-2 rounded-full bg-success" : "size-2 rounded-full bg-muted-foreground"} />
              <span className="truncate font-medium">{name}</span>
              <span className="ml-auto text-xs text-muted-foreground">
                {running ? "Running" : state === "starting" ? "Starting" : "Failed"}
              </span>
            </div>
            {address && (
              <a
                className="ml-4 inline-flex items-center gap-1 font-mono text-xs text-primary hover:underline"
                href={"http://" + address}
                target="_blank"
                rel="noreferrer"
              >
                {address}
                <ArrowUpRight className="size-3.5" />
              </a>
            )}
          </div>
        );
      })}
    </section>
  );
}
