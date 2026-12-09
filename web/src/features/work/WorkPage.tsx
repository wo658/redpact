import { uiCopy } from "../../ui/copy";
import { AskPanel } from "./AskPanel";
import { SideSplitter, useSideSplit } from "../../ui/split";
import { Toast } from "../../ui/Toast";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Menu } from "@openai/apps-sdk-ui/components/Menu";
import { ChevronDown, MessageSquare } from "lucide-react";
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

const tabLabels: Record<WorkTab, string> = { report: "Report", tests: "Tests", changes: "Changes" };

type Dialog = { kind: "changes"; text: string } | { kind: "fix" } | { kind: "push"; remote: string; go: () => void };

// WorkPage frames one piece of work: the header (branch, state, actions) and
// the Report, Tests and Changes tabs; the shell puts the tab's page inside.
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

  // deliveryButton is the primary action and, in its menu, the choices it
  // acts on. Built only for kinds that come from a loaded report.
  const deliveryButton = () => {
    const title = deliveryTitle(mode, r!.version, into);
    return (
      <span className="split-btn">
        <Button color="primary" size="xs" pill disabled={busy} title={title} onClick={() => deliver(mode)}>
          {deliveryModeLabels[mode]}
        </Button>
        <Menu>
          <Menu.Trigger>
            <Button color="primary" size="xs" pill uniform disabled={busy} aria-label="Delivery options">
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
  const requestChanges = (
    <Button color="secondary" variant="ghost" size="xs" pill disabled={busy} onClick={() => openChanges()}>
      Fix
    </Button>
  );
  const rerun = (primary: boolean) => (
    <Button
      color={primary ? "primary" : "secondary"}
      variant={primary ? "solid" : "ghost"}
      size="xs"
      pill
      disabled={busy}
      onClick={() => act(() => client.retest(checkoutId))}
    >
      Rerun
    </Button>
  );

  let actions: ReactNode = null;
  const menu: MenuAction[] = [];
  switch (kind) {
    case "ready":
    case "merge_failed":
      actions = (
        <>
          {requestChanges}
          {deliveryButton()}
        </>
      );
      break;
    case "blocked":
      actions = (
        <>
          {rerun(false)}
          <Button
            color="primary"
            size="xs"
            pill
            disabled={busy}
            onClick={() => {
              setDialogError(undefined);
              setDialog({ kind: "fix" });
            }}
          >
            Fix
          </Button>
        </>
      );
      if (r && reportActions(r).merge) {
        menu.push({ label: "Merge anyway", onSelect: () => deliver("merge") });
      }
      break;
    case "broken":
      actions = rerun(true);
      break;
    case "none":
      if (r?.state === "merging" && r.delivery?.how !== "pr") {
        actions = (
          <Button color="secondary" size="xs" pill disabled>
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
            actions={actions}
            menu={menu}
            onCopied={onCopied}
          />
          <div className="work-views">
            <Tabs
              label="Work"
              panel="work-panel"
              tabs={(Object.keys(tabLabels) as WorkTab[]).map((t) => ({
                label: tabLabels[t],
                href: routeHref({ page: "work", checkout: checkoutId, tab: t }),
                current: t === tab,
                count: t === "changes" && row ? row.files.length : undefined,
              }))}
            />
            <div className="report-tools" ref={setToolbar} />
            <Button
              color="secondary"
              variant="ghost"
              size="sm"
              uniform
              aria-label="Ask"
              aria-pressed={ask && !!r?.summary}
              disabled={!r?.summary}
              title={r?.summary ? uiCopy.workPage.askAboutThisWork : uiCopy.workPage.askNeedsAReport}
              onClick={() => setAsk(!ask)}
            >
              <MessageSquare className="icon" />
            </Button>
          </div>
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
