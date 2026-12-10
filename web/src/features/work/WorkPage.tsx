import { LoadingIndicator } from "@openai/apps-sdk-ui/components/Indicator";
import { uiCopy } from "../../ui/copy";
import { AskPanel } from "./AskPanel";
import { SideSplitter, useSideSplit } from "../../ui/split";
import { Toast } from "../../ui/Toast";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Menu } from "@openai/apps-sdk-ui/components/Menu";
import { ChevronDown, MessageSquare, Play } from "lucide-react";
import { useState, type ReactNode } from "react";
import { useClient } from "../../api/context";
import { useCheckout, useDeliveryOptions, useInbox, useReport, useRun } from "../../api/queries";
import { deliveryRefusalIsPause, deliveryRefusalText } from "../../model/delivery";
import { refusalText, reportActions } from "../../model/report";
import { deliveryModeLabels, deliveryTitle, fixNote, fixTargets, headerKind, type DeliveryMode } from "../../model/review";
import { routeHref, type WorkTab } from "../../model/route";
import { ReportToolbar } from "../../ui/reportToolbar";
import { Status } from "../../ui/status";
import { Tabs } from "../../ui/Tabs";
import { ToolbarButton, WorkHeader } from "../../ui/WorkHeader";
import { ChangeRequestDialog } from "./ChangeRequestDialog";
import { PushDialog } from "./PushDialog";
import { consentToPush, pushConsented } from "../../ui/pushConsent";

const tabLabels: Record<WorkTab, string> = { report: "Report", tests: "Tests", changes: "Diff" };

const lineTotals = (files: { insertions: number; deletions: number }[]) => ({
  added: files.reduce((n, f) => n + f.insertions, 0),
  deleted: files.reduce((n, f) => n + f.deletions, 0),
});

type Dialog = { kind: "changes"; text: string } | { kind: "fix" } | { kind: "push"; remote: string; go: () => void };

// WorkPage frames one piece of work: the header (branch, state, actions) and
// the Report, Tests and Diff tabs; the shell puts the tab's page inside.
// The header's actions follow the work's state (model/review.ts); they are
// built here, once for every tab, and so is the change request dialog.
export function WorkPage({
  checkoutId,
  projectId,
  tab,
  onCopied,
  children,
}: {
  checkoutId: string;
  projectId: string | undefined;
  tab: WorkTab;
  onCopied: (text: string) => void;
  children: ReactNode;
}) {
  const client = useClient();
  const checkout = useCheckout(checkoutId);
  const { data: inbox } = useInbox(projectId);
  const report = useReport(checkoutId);
  const row = inbox?.rows.find((r) => r.checkoutId === checkoutId);
  const r = report.error ? undefined : report.data;
  const run = useRun(r?.facts.runId);
  // The checkout's latest run, which may be newer than the report's.
  const last = useRun(checkout.data?.lastRunId);
  const options = useDeliveryOptions(checkoutId);
  const [picked, setPicked] = useState<DeliveryMode | null>(null);
  const [autoResolve, setAutoResolve] = useState(true);
  const [dialog, setDialog] = useState<Dialog | null>(null);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<{ text: string; pause: boolean }>();
  const [dialogError, setDialogError] = useState<string>();

  // Every tab takes the window's width and fills its height, so the diff,
  // the report, a test's log and the Ask panel each scroll inside their pane.
  const [toolbar, setToolbar] = useState<HTMLDivElement | null>(null);
  const [ask, setAsk] = useState(false);
  const split = useSideSplit({ name: "report-ask", initial: 380, min: 300, mainMin: 300, side: "right" });
  const c = checkout.data;
  if (!c) {
    return (
      <div className="page compact-page">
        <Status loading={checkout.loading} error={checkout.error} />
      </div>
    );
  }

  // An action's result arrives as an event that refreshes the report and
  // the lists (api/live.ts). A refusal sends none, so the report is asked
  // for again: it changed under the reader.
  const act = (
    call: () => Promise<unknown>,
    words: (code: string) => string = refusalText,
    pause: (code: string) => boolean = () => false,
  ) => {
    setBusy(true);
    setRefusal(undefined);
    call().then(
      () => setBusy(false),
      (e: Error) => {
        setBusy(false);
        setRefusal({ text: words(e.message), pause: pause(e.message) });
        report.refresh();
      },
    );
  };
  const send = (body: string, failures?: { test: string; cases: number[] }) => {
    const runId = r?.facts.runId;
    setBusy(true);
    setDialogError(undefined);
    client.requestChanges(checkoutId, body, failures && runId ? { run: runId, ...failures } : undefined).then(
      () => {
        setBusy(false);
        setDialog(null);
      },
      (e: Error) => {
        setBusy(false);
        setDialogError(refusalText(e.message));
      },
    );
  };

  const testing = c.queuePosition !== null || Boolean(row?.run);
  // The last run's new failures, marked on the Tests tab.
  const newFailures = (run.data?.tests ?? []).reduce((n, t) => n + (t.newFailures ?? 0), 0);
  const lastTests = last.data?.tests ?? [];
  const progress =
    last.data?.status === "running" || last.data?.status === "queued"
      ? { done: lastTests.filter((t) => t.status === "finished").length, total: lastTests.length }
      : undefined;
  const kind = headerKind({ report: r ?? null, verdict: r?.facts.verdict?.state ?? null, testing });
  const canRequest = r ? reportActions(r).requestChanges : false;
  const openChanges = (text = "") => {
    setDialogError(undefined);
    setDialog({ kind: "changes", text });
  };

  // The ways of delivering. The settings pick the first;
  // a pick in the menu lasts for this page. A pull request is offered only
  // when the runtime can open one.
  const pr = options.data?.pr;
  const prAvailable = pr?.available ?? false;
  const mode: DeliveryMode = picked ?? (options.data?.how === "pr" && prAvailable ? "pr" : "merge");
  // A repository without a base branch has nothing to deliver into; the
  // runtime then refuses the request.
  const into = c.base ?? "";
  // Delivering is the person's decision on the version they read: the
  // runtime refuses it when a newer summary came in meanwhile.
  const deliverAs = (how: DeliveryMode) =>
    how === "pr"
      ? client.deliver(checkoutId, r!.version, how, into, false, pr?.remote)
      : client.deliver(checkoutId, r!.version, how, into, autoResolve);
  // Pushing publishes the branch: the first push to a remote asks first.
  const withConsent = (how: DeliveryMode, go: () => void) => {
    if (how === "pr" && pr && !pushConsented(c.repo, pr.remote)) {
      setDialog({ kind: "push", remote: pr.remote, go });
      return;
    }
    go();
  };
  const deliver = (how: DeliveryMode) => withConsent(how, () => act(() => deliverAs(how), deliveryRefusalText, deliveryRefusalIsPause));

  // deliveryButton is the header's one decision and, in its menu, how to
  // deliver: one word in a capsule, as a toolbar holds no solid button.
  // Blocked work keeps it too: merging it is still the person's call.
  // Built only for kinds that come from a loaded report.
  const deliveryButton = () => {
    const title = deliveryTitle(mode, r!.version, into);
    return (
      <span className="tool-group split-btn" role="group" aria-label="Delivery">
        <Button color="secondary" variant="ghost" size="sm" pill disabled={busy} title={title} onClick={() => deliver(mode)}>
          {deliveryModeLabels[mode]}
        </Button>
        <span className="split-sep" aria-hidden="true" />
        <Menu>
          <Menu.Trigger>
            <Button color="secondary" variant="ghost" size="sm" pill uniform disabled={busy} aria-label="Delivery options">
              <ChevronDown className="icon" aria-hidden="true" />
            </Button>
          </Menu.Trigger>
          <Menu.Content align="end" minWidth={300}>
            <Menu.RadioGroup<DeliveryMode> value={mode} onChange={setPicked} indicatorPosition="start">
              <Menu.RadioItem value="merge">Merge into {c.base} here</Menu.RadioItem>
              <Menu.RadioItem value="pr" disabled={!prAvailable}>
                Open a pull request into origin/{c.base}
              </Menu.RadioItem>
            </Menu.RadioGroup>
            {!prAvailable && pr?.reason && <p className="menu-note t-meta">Pull request: {pr.reason}</p>}
            <Menu.Separator />
            <Menu.CheckboxItem
              checked={autoResolve}
              indicatorPosition="start"
              onCheckedChange={(on) => setAutoResolve(on === true)}
              // An option, not an action: the menu stays open.
              onSelect={(e) => e.preventDefault()}
            >
              Resolve merge conflicts automatically
            </Menu.CheckboxItem>
          </Menu.Content>
        </Menu>
      </span>
    );
  };
  // Review decides one thing, merging, so the header shows only that.
  // Asking for changes or a fix starts in the Ask panel, and running the
  // tests again is a tool of the Tests tab.
  const openFix = () => {
    setDialogError(undefined);
    setDialog({ kind: "fix" });
  };

  let actions: ReactNode = null;
  let request: { label: string; onSelect: () => void } | null = null;
  switch (kind) {
    case "ready":
    case "merge_failed":
      actions = deliveryButton();
      request = { label: "Request changes…", onSelect: () => openChanges() };
      break;
    case "blocked":
      if (r && reportActions(r).merge) {
        actions = deliveryButton();
      }
      request = { label: "Request a fix…", onSelect: openFix };
      break;
    case "none":
      if (r?.state === "merging" && r.delivery?.how !== "pr") {
        actions = (
          <span className="tool-group" role="group" aria-label="Delivery">
            <Button color="secondary" variant="ghost" size="sm" pill disabled>
              <LoadingIndicator aria-hidden="true" />
              Merging…
            </Button>
          </span>
        );
      }
      break;
  }

  return (
    <ReportToolbar.Provider value={toolbar}>
      <div className="page compact-page page-wide page-fill">
        <WorkHeader
          branch={c.branch}
          path={c.path}
          onCopied={onCopied}
          views={
            <Tabs
              label="Work"
              panel="work-panel"
              tabs={(Object.keys(tabLabels) as WorkTab[]).map((t) => ({
                label: tabLabels[t],
                href: routeHref({ page: "work", checkout: checkoutId, tab: t }),
                current: t === tab,
                lines: t === "changes" && row ? lineTotals(row.files) : undefined,
                failures: t === "tests" && !progress ? newFailures : undefined,
                progress: t === "tests" ? progress : undefined,
              }))}
            />
          }
          tools={
            <>
              {/* The report's own tools (its version) and the Tests tab's, before the decision. */}
              <div className="report-tools" ref={setToolbar} />
              {(tab === "tests" || kind === "broken") && (
                <span className="tool-group" role="group" aria-label="Tests">
                  <ToolbarButton label="Run tests" disabled={busy || testing} onClick={() => act(() => client.retest(checkoutId))}>
                    <Play className="icon" aria-hidden="true" />
                  </ToolbarButton>
                </span>
              )}
            </>
          }
          actions={
            <>
              {actions}
              <span className="tool-group" role="group" aria-label="Ask panel">
                <ToolbarButton
                  label="Ask"
                  aria-pressed={ask && !!r?.summary}
                  disabled={!r?.summary}
                  title={r?.summary ? uiCopy.workPage.askAboutThisWork : uiCopy.workPage.askNeedsAReport}
                  onClick={() => setAsk(!ask)}
                >
                  <MessageSquare className="icon" />
                </ToolbarButton>
              </span>
            </>
          }
        />
        <div id="work-panel" role="tabpanel" aria-label={tabLabels[tab]} className="work-panel tab-panel is-fill">
          {refusal && <Toast key={refusal.text} color={refusal.pause ? "info" : "danger"} text={refusal.text} />}
          <div className="review" style={split.style}>
            <div className="work-content">{children}</div>
            {ask && r?.summary && (
              <>
                <SideSplitter label="Resize the Ask panel" {...split} />
                <AskPanel checkoutId={checkoutId} version={r.version} onUseAnswer={canRequest ? openChanges : null} request={request} />
              </>
            )}
          </div>
        </div>
        {dialog?.kind === "changes" && (
          <ChangeRequestDialog
            title={uiCopy.workPage.requestChanges}
            initial={dialog.text}
            busy={busy}
            error={dialogError}
            onSend={(body) => send(body)}
            onClose={() => setDialog(null)}
          />
        )}
        {dialog?.kind === "push" && (
          <PushDialog
            remote={dialog.remote}
            branch={c.branch}
            into={into}
            onPush={() => {
              consentToPush(c.repo, dialog.remote);
              setDialog(null);
              dialog.go();
            }}
            onClose={() => setDialog(null)}
          />
        )}
        {dialog?.kind === "fix" && (
          <ChangeRequestDialog
            title={uiCopy.workPage.requestAFix}
            initial={fixTargets(run.data ?? null).length > 0 ? "" : fixNote(run.data ?? null)}
            targets={fixTargets(run.data ?? null)}
            busy={busy}
            error={dialogError}
            onSend={send}
            onClose={() => setDialog(null)}
          />
        )}
      </div>
    </ReportToolbar.Provider>
  );
}
