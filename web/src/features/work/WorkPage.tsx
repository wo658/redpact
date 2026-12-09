import { uiCopy } from "../../ui/copy";
import { AskPanel } from "./AskPanel";
import { SideSplitter, useSideSplit } from "../../ui/split";
import { Toast } from "../../ui/Toast";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Menu } from "@openai/apps-sdk-ui/components/Menu";
import { ChevronDown, GitMerge, MessageSquare } from "lucide-react";
import { useState, type ReactNode } from "react";
import { useClient } from "../../api/context";
import { useCheckout, useDeliveryOptions, useInbox, useReport, useRun } from "../../api/queries";
import { deliveryRefusalIsPause, deliveryRefusalText } from "../../model/delivery";
import { workState } from "../../model/inbox";
import { refusalText, reportActions } from "../../model/report";
import { deliveryModeLabels, deliveryTitle, fixNote, fixTargets, headerKind, type DeliveryMode } from "../../model/review";
import { routeHref, type WorkTab } from "../../model/route";
import { ReportToolbar } from "../../ui/reportToolbar";
import { Status } from "../../ui/status";
import { Tabs } from "../../ui/Tabs";
import { WorkHeader, type MenuAction } from "../../ui/WorkHeader";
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
  const options = useDeliveryOptions(checkoutId);
  const [picked, setPicked] = useState<DeliveryMode | null>(null);
  const [autoResolve, setAutoResolve] = useState(true);
  const [dialog, setDialog] = useState<Dialog | null>(null);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<{ text: string; pause: boolean }>();
  const [dialogError, setDialogError] = useState<string>();

  // Changes and Report take the window's width and fill its height, so the
  // diff, the report and the Ask panel each scroll inside their pane. Tests
  // is read in a column.
  const [toolbar, setToolbar] = useState<HTMLDivElement | null>(null);
  const [ask, setAsk] = useState(false);
  const split = useSideSplit({ name: "report-ask", initial: 380, min: 300, mainMin: 300, side: "right" });
  const fill = ask || tab === "changes" || tab === "report";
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
  // deliver. Work that is not ready keeps it, outlined: merging it is still
  // the person's call. Built only for kinds that come from a loaded report.
  const deliveryButton = (ready: boolean) => {
    const title = deliveryTitle(mode, r!.version, into);
    const look = ready ? ({ color: "primary" } as const) : ({ color: "secondary", variant: "outline" } as const);
    return (
      <span className="split-btn">
        <Button {...look} size="sm" pill disabled={busy} title={title} onClick={() => deliver(mode)}>
          <GitMerge className="icon" aria-hidden="true" />
          {deliveryModeLabels[mode]}
        </Button>
        <Menu>
          <Menu.Trigger>
            <Button {...look} size="sm" pill uniform disabled={busy} aria-label="Delivery options">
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
  // Review decides one thing, merging, so the header shows only that; the
  // other ways to move the work on wait in More actions.
  const openFix = () => {
    setDialogError(undefined);
    setDialog({ kind: "fix" });
  };
  const rerun: MenuAction = { label: "Rerun tests", onSelect: () => act(() => client.retest(checkoutId)) };

  let actions: ReactNode = null;
  const menu: MenuAction[] = [];
  switch (kind) {
    case "ready":
    case "merge_failed":
      actions = deliveryButton(true);
      menu.push({ label: "Request changes…", onSelect: () => openChanges() });
      break;
    case "blocked":
      if (r && reportActions(r).merge) {
        actions = deliveryButton(false);
      }
      menu.push({ label: "Request a fix…", onSelect: openFix }, rerun);
      break;
    case "broken":
      menu.push(rerun);
      break;
    case "none":
      if (r?.state === "merging" && r.delivery?.how !== "pr") {
        actions = (
          <Button color="secondary" variant="outline" size="sm" pill disabled>
            Merging…
          </Button>
        );
      }
      break;
  }

  return (
    <ReportToolbar.Provider value={toolbar}>
      <div className={fill ? "page compact-page page-wide page-fill" : "page compact-page work-tests"}>
        <header className="work-head">
          <WorkHeader
            branch={c.branch}
            path={c.path}
            state={row ? workState(row) : undefined}
            crumb={[{ label: row?.repo ?? c.repo }]}
            menu={menu}
            onCopied={onCopied}
            views={
              <>
                <Tabs
                  label="Work"
                  panel="work-panel"
                  tabs={(Object.keys(tabLabels) as WorkTab[]).map((t) => ({
                    label: tabLabels[t],
                    href: routeHref({ page: "work", checkout: checkoutId, tab: t }),
                    current: t === tab,
                    lines: t === "changes" && row ? lineTotals(row.files) : undefined,
                  }))}
                />
                {/* The report's own tools (its version) sit right after the tabs, as the Report tab's. */}
                <div className="report-tools" ref={setToolbar} />
              </>
            }
            actions={
              <>
                {actions}
                <Button
                  color="secondary"
                  variant="outline"
                  size="sm"
                  pill
                  uniform
                  aria-label="Ask"
                  aria-pressed={ask && !!r?.summary}
                  disabled={!r?.summary}
                  title={r?.summary ? uiCopy.workPage.askAboutThisWork : uiCopy.workPage.askNeedsAReport}
                  onClick={() => setAsk(!ask)}
                >
                  <MessageSquare className="icon" />
                </Button>
              </>
            }
          />
        </header>
        <div
          id="work-panel"
          role="tabpanel"
          aria-label={tabLabels[tab]}
          className={fill ? "work-panel tab-panel is-fill" : "work-panel tab-panel"}
        >
          {refusal && <Toast key={refusal.text} color={refusal.pause ? "info" : "danger"} text={refusal.text} />}
          <div className="review" style={split.style}>
            <div className="work-content">{children}</div>
            {ask && r?.summary && (
              <>
                <SideSplitter label="Resize the Ask panel" {...split} />
                <AskPanel checkoutId={checkoutId} version={r.version} onUseAnswer={canRequest ? openChanges : null} />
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
