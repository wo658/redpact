import { toast } from "sonner";
import { InlineAlert } from "@/components/ui/alert";
// Reviews split view adapted from github.com/ln-dev7/circle (MIT, licenses/circle.txt).
import { useState, useEffect, useRef } from "react";
import { WorktreeHeader } from "./worktree-header";
import { ReviewToolbar, reviewTabs, type DeliverHow } from "./review-toolbar";
import type { DeliveryOptions, StatusAnswer, WorktreeAppOutput } from "@/api/generated/api";
import { ReviewOverview } from "./review-overview";
import { ReviewDiff } from "./review-diff";
import type { View } from "@/api/generated/report";
import type { Listing } from "@/api/generated/config";
import type { Changes } from "@/api/generated/git";
import type { Checkout, Delivery, Run } from "@/api/generated/evidence";
import { Tabs, TabsContent } from "@/components/ui/tabs";

import { WorktreeTests } from "@/components/work/test-results";
import { label, type Tree } from "./navigation";
import { deliveryStatus, mergeBlocker } from "./delivery-status";
import { ChatPanel, type createChatStore } from "./chat-panel";
import { ChangeRequest } from "./change-request";
import { Button } from "@/components/ui/button";
import { useShortcuts } from "@/hooks/use-shortcuts";
import { useHold } from "./resume";
import { imageUrl, useResource, type Read, type Write } from "./resource";

export function ReviewDetail({
  initialTab,
  initialChat = false,
  onView,
  initialRunId,
  chatStore,
  onRefresh,
  tree,
  read,
  write,
  onRemoved,
}: {
  initialTab?: string;
  initialChat?: boolean;
  /** onView hears which tab is shown and whether the agent chat is open. */
  onView?: (tab: string, chat: boolean) => void;
  initialRunId?: string;
  chatStore?: ReturnType<typeof createChatStore>;
  onRefresh?: () => void;
  tree: Tree;
  read: Read;
  write: Write;
  onRemoved: () => void;
}) {
  const [tab, setTab] = useState(initialTab || (initialRunId ? "Tests" : "Overview"));

  const [file, setFile] = useState("");
  const [chat, setChat] = useState(initialChat);
  useEffect(() => onView?.(tab, chat), [onView, tab, chat]);
  const [started, setStarted] = useState<string[]>([]);
  const [history, setHistory] = useState(false);
  const [revision, setRevision] = useState(0);
  const [busy, setBusy] = useState(false);
  const [accepted, setAccepted] = useState<{ delivery: Delivery; previous?: View }>();
  const [previousRun, setPreviousRun] = useState<string | null>();
  const [viewingVersion, setViewingVersion] = useState<number>();
  const [asking, setAsking] = useState(false);
  const path = "checkouts/" + encodeURIComponent(tree.checkoutId);
  const checkout = useResource<Checkout>(read, path, revision);
  const ref = checkout.data?.report === undefined ? tree.report : checkout.data.report;
  // Every checkout answers one: without a submitted report it still holds the
  // commits, files and delivery of the work.
  const report = useResource<View>(read, "reports/" + encodeURIComponent(ref?.id ?? tree.checkoutId), revision);
  const view = report.data;
  const commands = useResource<Listing>(read, "repos/" + encodeURIComponent(tree.repoId) + "/tests", 0);
  const options = useResource<DeliveryOptions>(read, path + "/deliveryOptions", 0);
  const session = useResource<StatusAnswer>(read, path + "/status", revision);
  const app = useResource<WorktreeAppOutput>(read, path + "/app", revision);
  const changes = useResource<Changes>(read, tab === "Diff" ? path + "/changes" : "", view?.version ?? 0);
  const ids = [
    ...new Set(
      [
        checkout.data?.lastRunId === previousRun ? started[0] : undefined,
        checkout.data?.lastRunId,
        ...started,
        tree.run?.id,
        checkout.data?.lastFullRunId,
        view?.facts.runId,
        initialRunId,
      ].filter((id): id is string => !!id),
    ),
  ];
  const [picked, setPicked] = useState(initialRunId ?? "");
  const current = picked || ids[0];
  const latest = useResource<Run>(read, ids[0] ? "runs/" + encodeURIComponent(ids[0]) : "", revision);
  const past = useResource<Run>(read, current && current !== ids[0] ? "runs/" + encodeURIComponent(current) : "", revision);
  const run = current === ids[0] ? latest : past;
  const verdict = view?.facts.verdict ?? checkout.data?.verdict ?? tree.verdict;
  const running = latest.data?.status === "running" || latest.data?.status === "queued";
  const recorded = view?.delivery ?? checkout.data?.delivery;
  const delivery = accepted && (view === accepted.previous || !recorded?.state) ? accepted.delivery : recorded;
  const { label: status, mode } = deliveryStatus(view, delivery);
  const merging = mode === "pending";
  const retry = mode === "retry";
  const settled = mode === "settled";
  const pr = options.data?.pr;
  // A retry, a merge to read first or a delivery under way keeps the way it was asked for; otherwise
  // the settings pick, unless a pull request cannot be opened.
  const how: DeliverHow =
    (retry || merging || mode === "review") && delivery?.how ? delivery.how : options.data?.how === "pr" && pr?.available ? "pr" : "merge";
  const prUrl = delivery?.state === "pr_open" || (!delivery?.state && view?.state === "pr_open") ? delivery?.url : undefined;
  const waiting = checkout.loading || report.loading || latest.loading || past.loading;
  const failed = report.failed || checkout.failed || latest.failed;
  // Without any answer there is no status; one from before a restart still holds.
  const unknown = [report, checkout, latest].some((r) => r.failed && !r.data);
  const wasActive = useRef(false);
  useEffect(() => {
    if (waiting) {
      return;
    }
    if (!failed && wasActive.current && !running && !merging) {
      wasActive.current = false;
      onRefresh?.();
    }
  }, [waiting, failed, running, merging, onRefresh]);
  const appStarting = app.data?.app?.state === "starting";
  useEffect(() => {
    function refresh() {
      setRevision((n) => n + 1);
    }
    window.addEventListener("focus", refresh);
    const timer = waiting
      ? undefined
      : window.setTimeout(refresh, failed || running || merging || run.data?.status === "running" || appStarting ? 2000 : 15000);
    return () => {
      window.removeEventListener("focus", refresh);
      window.clearTimeout(timer);
    };
  }, [waiting, failed, running, merging, run.data?.status, appStarting]);
  useHold(busy);
  async function act(action: () => Promise<unknown>, success: string) {
    setBusy(true);
    try {
      await action();
      if (success) {
        toast.success(success, { id: tree.checkoutId + success });
      }
    } catch {
      toast.error("Couldn’t complete the action. Check the worktree and try again.");
    } finally {
      setBusy(false);
    }
  }
  const base = view?.facts.base ?? tree.base;
  const earlierVersion = viewingVersion !== undefined && viewingVersion !== view?.version;
  const reason = earlierVersion
    ? "Select the latest report to merge."
    : failed
      ? "Couldn’t refresh the worktree."
      : settled || merging || (!view && report.loading)
        ? ""
        : mergeBlocker(view, base, tree.branch, running);
  const ready = !reason && !waiting && !settled && !merging && (!view?.summary || view.state === "review" || retry);
  const statusLabel = unknown
    ? "Unavailable"
    : status ||
      (running
        ? "Tests running"
        : view?.summary?.stale
          ? "Stale"
          : verdict?.state
            ? verdict.state[0].toUpperCase() + verdict.state.slice(1)
            : undefined);
  const agentDisabled = !view?.summary && !(ref && report.loading);
  const tests = commands.data?.tests ?? [];
  const title =
    view?.summary && view.summary.format !== "html"
      ? view.summary.text
          .trim()
          .split("\n")[0]
          .replace(/^#+\s+/, "")
      : "";
  const hasTitle = !!title && title.length <= 110;

  function runAll() {
    void act(async () => {
      // Retest passes the runtime's own environment to the tests, as a
      // run from the web has no shell to take variables from.
      const result = (await write(path + ":retest", {})) as Run;
      const id = result.id;
      if (id) {
        wasActive.current = true;
        setPreviousRun(checkout.data?.lastRunId);
        setRevision((n) => n + 1);
        setStarted((prev) => [id, ...prev]);
        setPicked("");
        setHistory(false);
        setTab("Tests");
      }
    }, "Full test run requested.");
  }
  function pick(name: string) {
    setTab(name);
    setHistory(false);
    setFile("");
  }
  useShortcuts(Object.fromEntries(reviewTabs.map((name, i) => ["alt+" + (i + 1), () => pick(name)])));
  function open(name: "Tests" | "Diff", filePath = "") {
    if (name === "Diff") {
      setFile(filePath);
      setTab(name);
      return;
    }
    setHistory(false);
    setTab(name);
  }
  return (
    <div className="flex h-full flex-col overflow-hidden">
      <WorktreeHeader
        tree={tree}
        files={tab === "Diff" && changes.data?.total ? undefined : view?.facts.files}
        busy={busy}
        running={running}
        base={tab === "Overview" ? undefined : base}
        runDisabled={!tests.length || commands.loading || !!commands.failed || !!commands.data?.error || merging}
        status={tab === "Overview" ? undefined : statusLabel}
        canRemove={!ids.length && !checkout.loading && !checkout.failed}
        runAll={runAll}
        onHistory={() => {
          setHistory(true);
          setTab("Tests");
        }}
        onReveal={() => void act(() => write(path + ":reveal", {}), "Folder requested.")}
        onCopy={(value, message) => void act(() => navigator.clipboard.writeText(value), message)}
        onRequestChanges={view?.state === "review" && ref && !earlierVersion ? () => setAsking(true) : undefined}
        onRemove={() =>
          void act(async () => {
            await write(path);
            onRemoved();
          }, "")
        }
      />

      {retry && (
        <InlineAlert className="mx-3 mt-2 w-auto">
          {delivery?.detail || delivery?.reason?.replaceAll("_", " ") || "Couldn’t merge this branch."}
          {!!delivery?.conflicts?.length && " · " + delivery.conflicts.join(", ")}
          {!!delivery?.conflicts?.length && delivery.how !== "pr" && (
            <Button
              size="sm"
              variant="outline"
              className="mt-2 block"
              disabled={busy}
              onClick={() =>
                void act(async () => {
                  const next = (await write(path + ":fix", {})) as Delivery;
                  wasActive.current = true;
                  setAccepted({ delivery: { ...next, how: next.how || delivery.how }, previous: view });
                  setRevision((n) => n + 1);
                }, "Conflict resolution requested.")
              }
            >
              Resolve conflicts
            </Button>
          )}
        </InlineAlert>
      )}
      <Tabs value={tab} onValueChange={pick} className="min-h-0 flex-1 gap-0">
        <ReviewToolbar
          base={base}
          disabled={!ready || busy}
          merging={merging}
          retry={retry}
          reason={reason}
          agentDisabled={agentDisabled}
          chat={chat}
          onAgent={() => setChat(!chat)}
          how={how}
          pr={pr}
          url={prUrl || undefined}
          onMerge={(asked) => {
            if (view && ready) {
              const body =
                asked === "pr"
                  ? { version: view.version, how: asked, into: base, remote: pr?.remote ?? "" }
                  : { version: view.version, how: asked, into: base };
              // Work without a report has no version to tell it apart, so
              // the request names the commit on screen.
              const seen = view.summary ? body : { ...body, head: view.facts.head };
              void act(
                async () => {
                  const next = (await write(path + ":deliver", seen)) as Delivery;
                  wasActive.current = true;
                  setAccepted({ delivery: { ...next, how: next.how || asked }, previous: view });
                  setRevision((n) => n + 1);
                },
                asked === "pr" ? "Pull request requested." : "Merge requested.",
              );
            }
          }}
        />
        <div className="relative flex min-h-0 flex-1">
          <TabsContent value="Overview" className="@container min-w-0 overflow-auto">
            <ReviewOverview
              projectId={checkout.data?.projectId}
              revision={revision}
              onVersionChange={setViewingVersion}
              selectedVersion={viewingVersion}
              read={read}
              tree={{ ...tree, report: ref }}
              view={view}
              statusLabel={statusLabel}
              title={hasTitle ? title : ""}
              base={base ?? ""}
              tests={run.data?.tests?.length ?? tests.length}
              open={open}
              loading={report.loading}
              failed={report.failed}
              session={session.data?.ok ? session.data : undefined}
              app={app.data?.app}
              onApp={async (verb) => {
                try {
                  await write(path + "/app:" + verb, {});
                } finally {
                  setRevision((n) => n + 1);
                }
              }}
              onStartServices={async () => {
                try {
                  await write(path + "/services:start", {});
                } finally {
                  // A failed start may still have started some of them.
                  setRevision((n) => n + 1);
                }
              }}
            />
          </TabsContent>
          <TabsContent value="Diff" className="min-w-0 overflow-auto">
            <ReviewDiff
              changes={changes}
              filePath={file}
              commits={view?.facts.commits ?? []}
              stats={tree.files ?? []}
              imageSource={(blob) => imageUrl(tree.repoId, blob)}
            />
          </TabsContent>
          <TabsContent value="Tests" className="min-w-0 overflow-auto">
            <WorktreeTests
              read={read}
              branch={label(tree)}
              base={base}
              run={{ ...run, loading: run.loading && !run.data }}
              tests={tests}
              commandsLoading={commands.loading}
              commandsFailed={!!(commands.failed || commands.data?.error)}
              history={history}
              onHistory={setHistory}
              ids={ids}
              current={current}
              onPick={setPicked}
              running={running}
              busy={busy || merging}
              onRun={runAll}
            />
          </TabsContent>
          <div className={chat ? "contents" : "hidden"}>
            <ChatPanel
              disabled={!view?.summary || earlierVersion}
              earlierVersion={earlierVersion}
              chatStore={chatStore}
              reportVersion={view?.version}
              read={read}
              write={write}
              path={path}
              onClose={() => setChat(false)}
              onSent={() => {
                setRevision((n) => n + 1);
                onRefresh?.();
              }}
            />
          </div>
        </div>
      </Tabs>
      {ref && (
        <ChangeRequest
          open={asking}
          onOpenChange={setAsking}
          onSend={async (body) => {
            await write("reports/" + encodeURIComponent(ref.id) + "/changeRequests", { body });
            toast.success("Change request sent.", { id: tree.checkoutId + "changes" });
            setRevision((n) => n + 1);
            onRefresh?.();
          }}
        />
      )}
    </div>
  );
}
