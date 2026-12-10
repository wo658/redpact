import { PanelLeft } from "lucide-react";
import { PageHeader } from "../../ui/PageHeader";
import { HeaderNavContext } from "../../ui/HeaderNav";
import { SidebarToggleContext } from "../../ui/sidebarToggle";
import { useCallback, useEffect, useRef, useState } from "react";
import { useHealth, useInbox, useProjects, useReposTests, useStack } from "../../api/queries";
import type { Project, Repo } from "../../api/types";
import { useClient } from "../../api/context";
import { routeHref, type Route } from "../../model/route";
import { deliveryHeadline } from "../../model/delivery";
import { setupStatus } from "../../model/setup";
import { infraStatus } from "../../model/stack";
import { AppOffline } from "../../ui/AppOffline";
import { useRoute } from "../../ui/router";
import { Status } from "../../ui/status";
import { uiCopy } from "../../ui/copy";
import { Toast, type ToastAction } from "../../ui/Toast";
import { AgentsPage } from "../agents/AgentsPage";
import { LoginDialog } from "../agents/LoginDialog";
import { SignIn } from "../agents/SignIn";
import { ChangesPage } from "../changes/ChangesPage";
import { CommitFiles } from "../changes/FilesAndDiff";
import { HistoryPage } from "../history/HistoryPage";
import { InfraPage } from "../infra/InfraPage";
import { ReportPage } from "../report/ReportPage";
import { SettingsWindow } from "../settings/SettingsWindow";
import { SetupPage } from "../setup/SetupPage";
import { GetStartedPage } from "../start/GetStartedPage";
import { TestsPage } from "../tests/TestsPage";
import { WorkPage } from "../work/WorkPage";
import { headerNav, Sidebar } from "./Sidebar";

// What the toolbar calls each page when the page itself cannot draw.
const pageNames: Record<Route["page"], string> = {
  history: "History",
  agents: "Agents",
  infra: "Infra",
  setup: "Set up",
  start: "Get started",
  work: "",
};

// AppShell is the window: the sidebar, and the page the URL names beside it.
// Without the runtime there is nothing to show but how to start it.
export function AppShell({ sample = false }: { sample?: boolean }) {
  const route = useRoute();
  const health = useHealth();
  const updatedTo = useRuntimeUpdate(health.data?.version);
  const { data: known, error: knownError, loading: knownLoading } = useProjects();
  const [projectId, setProjectId] = useState<string>();
  const client = useClient();
  const [toast, setToast] = useState<{ key: string; text: string; action?: ToastAction }>();
  const [settings, setSettings] = useState(false);

  const project = known?.projects.find((p) => p.id === projectId) ?? known?.projects[0];
  const repos = project ? project.repoIds.flatMap((id) => known?.repos.find((r) => r.id === id) ?? []) : [];
  const { data: inbox } = useInbox(project?.id);
  useEffect(
    () =>
      client.subscribe((event) => {
        if (event.type === "merge.state") {
          const row = inbox?.rows.find((item) => item.checkoutId === event.checkoutId);
          const d = event.delivery;
          if (!row || d.how === "pr" || (event.state !== "merged" && event.state !== "merge_failed")) {
            return;
          }
          const merged = event.state === "merged";
          // The open report shows the failure details in its own toast.
          if (!merged && route.page === "work" && route.checkout === row.checkoutId && route.tab === "report") {
            return;
          }
          const link = merged
            ? routeHref({ page: "history", tab: "commit", repo: row.repoId, sha: d.commit || d.head })
            : routeHref({ page: "work", checkout: row.checkoutId, tab: d.runId ? "tests" : "report", run: d.runId });
          setToast({
            key: event.checkoutId + event.at,
            text: merged ? deliveryHeadline(d, row.branch) : `Merge failed for ${row.branch}`,
            action: { label: merged ? "View in graph" : d.runId ? "View log" : "View report", href: link },
          });
          return;
        }
        if (event.type !== "run.finished" || !inbox?.rows.some((row) => row.checkoutId === event.checkoutId)) {
          return;
        }
        if (event.result !== "passed" && event.result !== "failed") {
          return;
        }
        const passed = event.result === "passed";
        setToast({
          key: event.runId,
          text: passed ? "Tests passed" : "Tests failed",
          action: {
            label: passed ? "View report" : "View log",
            href: routeHref({ page: "work", checkout: event.checkoutId, tab: passed ? "report" : "tests" }),
          },
        });
      }),
    [client, inbox, route],
  );
  const { data: stack } = useStack(project?.id);
  const { data: repoTests } = useReposTests(repos.map((r) => r.id));
  const offline = Boolean(health.error) && !health.data;
  const infra = infraStatus(stack?.services ?? []);
  const setup = setupStatus(repoTests ?? []);

  const query = "(max-width: 960px)";
  const [compact, setCompact] = useState(() => window.matchMedia?.(query).matches ?? false);
  const [drawer, setDrawer] = useState(false);
  const [collapsed, setCollapsed] = useState(readCollapsed);
  const toggle = useRef<HTMLButtonElement>(null);
  // A wide window shows the sidebar beside the page until its button folds
  // it away; a narrow one keeps it in a drawer.
  const visible = compact ? drawer : !collapsed;
  const dismiss = useCallback(() => {
    setDrawer(false);
    toggle.current?.focus();
  }, []);
  // ⌘, opens Settings from anywhere, as in every Mac app. It is a window
  // over the current page; following a link out of it closes it.
  useEffect(() => {
    function open(event: KeyboardEvent) {
      if ((event.metaKey || event.ctrlKey) && event.key === "," && !event.defaultPrevented) {
        event.preventDefault();
        setSettings(true);
      }
    }
    const close = () => setSettings(false);
    window.addEventListener("keydown", open);
    window.addEventListener("hashchange", close);
    return () => {
      window.removeEventListener("keydown", open);
      window.removeEventListener("hashchange", close);
    };
  }, []);
  const openSettings = useCallback(() => setSettings(true), []);
  const closeSettings = useCallback(() => setSettings(false), []);
  useEffect(() => {
    const media = window.matchMedia?.(query);
    function resize(event: MediaQueryListEvent) {
      setCompact(event.matches);
      setDrawer(false);
    }
    media?.addEventListener("change", resize);
    return () => media?.removeEventListener("change", resize);
  }, []);
  useEffect(() => {
    if (!drawer) {
      return;
    }
    function escape(event: KeyboardEvent) {
      if (event.key === "Escape" && !event.defaultPrevented) {
        dismiss();
      }
    }
    window.addEventListener("keydown", escape);
    window.addEventListener("hashchange", dismiss);
    return () => {
      window.removeEventListener("keydown", escape);
      window.removeEventListener("hashchange", dismiss);
    };
  }, [drawer, dismiss]);
  function toggleSidebar() {
    if (compact) {
      setDrawer(!drawer);
      return;
    }
    setCollapsed(!collapsed);
    writeCollapsed(!collapsed);
  }

  let content;
  if (offline) {
    // No page, so no toolbar of its own: an empty one holds the toggle.
    content = (
      <>
        <div className="page compact-page page-bare">
          {/* The page's name stays, as the design draws it. */}
          <PageHeader title={pageNames[route.page]} />
        </div>
        <AppOffline onRetry={health.refresh} />
      </>
    );
  } else if (!known) {
    content = (
      <div className="page compact-page">
        <PageHeader title="" />
        <Status loading={knownLoading} error={knownError} />
      </div>
    );
  } else if (route.page === "start" || !project) {
    // A machine with no repository yet starts here.
    content = <GetStartedPage signIn={LoginDialog} />;
  } else {
    // The toolbars' chips move between the sidebar's own pages and worktrees.
    content = (
      <HeaderNavContext.Provider value={headerNav(route, inbox, { infra, setup })}>
        <PageFor
          route={route}
          project={project}
          repos={repos}
          onCopied={(text) => setToast({ key: crypto.randomUUID(), text: `Copied ${text}` })}
        />
      </HeaderNavContext.Provider>
    );
  }

  // In a wide window one button serves both places: beside the project
  // while the sidebar shows, at the toolbar's left end once it is folded.
  // It is the same element in both, so it glides between them.
  const [open, shut] = compact ? ["Close sidebar", "Open sidebar"] : ["Hide sidebar", "Show sidebar"];
  const sidebarToggle = (
    <button
      className={compact ? "sidebar-toggle" : "sidebar-toggle sidebar-toggle-float"}
      type="button"
      ref={toggle}
      onClick={toggleSidebar}
      aria-expanded={visible}
      aria-controls="workspace-sidebar"
      aria-label={visible ? open : shut}
      title={visible ? open : shut}
    >
      <PanelLeft className="icon" aria-hidden="true" />
    </button>
  );
  // In a narrow window the drawer's button heads every toolbar and says how
  // much work needs you.
  const toolbarToggle = compact ? (
    <>
      {sidebarToggle}
      {compact && !offline && Boolean(inbox?.counts.needs_you) && (
        <span className="side-count t-meta">
          {inbox?.counts.needs_you}
          <span className="side-count-label"> need you</span>
        </span>
      )}
    </>
  ) : null;
  return (
    <div className={!compact && collapsed ? "rp shell is-collapsed" : "rp shell"}>
      {drawer && <div className="sidebar-backdrop" onClick={dismiss} />}
      {!compact && sidebarToggle}
      <div
        id="workspace-sidebar"
        className={!compact && collapsed ? "side-frame is-collapsed" : "side-frame"}
        hidden={compact && !drawer}
        inert={!visible || settings}
        onClick={(event) => {
          if (drawer && event.target instanceof Element && event.target.closest("a[href]")) {
            dismiss();
          }
        }}
      >
        <Sidebar
          sample={sample}
          route={route}
          projects={known?.projects ?? []}
          project={project}
          onPickProject={(id) => {
            setProjectId(id);
            if (drawer) {
              dismiss();
            }
          }}
          inbox={inbox}
          infra={infra}
          setup={setup}
          showStart={!offline && Boolean(known) && (!project || route.page === "start")}
          offline={offline}
          onOpenSettings={openSettings}
        />
      </div>
      <main inert={drawer || settings} className="shell-main">
        <SidebarToggleContext.Provider value={toolbarToggle}>{content}</SidebarToggleContext.Provider>
      </main>
      {settings && <SettingsWindow key={project?.id} project={project} repos={repos} signIn={SignIn} onClose={closeSettings} />}
      {updatedTo && (
        <Toast
          key={updatedTo}
          persist
          color="info"
          title={uiCopy.runtimeUpdated.title}
          description={uiCopy.runtimeUpdated.reloadFor(updatedTo)}
          actions={
            <button type="button" className="toast-link" onClick={() => window.location.reload()}>
              Reload
            </button>
          }
        />
      )}
      {toast && <Toast key={toast.key} text={toast.text} action={toast.action} onDone={() => setToast(undefined)} />}
    </div>
  );
}

// The folded sidebar is a per-browser convenience; storage may be off.
const collapsedKey = "redpact.sidebarCollapsed";
function readCollapsed(): boolean {
  try {
    return localStorage.getItem(collapsedKey) === "1";
  } catch {
    return false;
  }
}
function writeCollapsed(collapsed: boolean) {
  try {
    localStorage.setItem(collapsedKey, collapsed ? "1" : "0");
  } catch {
    // Only the choice is lost; the sidebar still folds.
  }
}

// useRuntimeUpdate returns the runtime's version once it differs from the
// one this page first met. `redpact update` swaps the binary and the next
// command restarts the runtime, but an open page keeps the old build's code
// talking to the new API until it reloads.
function useRuntimeUpdate(version: string | undefined): string | undefined {
  const [first, setFirst] = useState<string>();
  if (version && !first) {
    setFirst(version);
  }
  return first && version && version !== first ? version : undefined;
}

function PageFor({ route, project, repos, onCopied }: { route: Route; project: Project; repos: Repo[]; onCopied: (text: string) => void }) {
  switch (route.page) {
    case "work":
      return (
        <WorkPage key={route.checkout} checkoutId={route.checkout} projectId={project.id} tab={route.tab} onCopied={onCopied}>
          {route.tab === "report" && <ReportPage checkoutId={route.checkout} />}
          {route.tab === "tests" && <TestsPage runId={route.run} checkoutId={route.checkout} />}
          {route.tab === "changes" && <ChangesPage checkoutId={route.checkout} file={route.file} />}
        </WorkPage>
      );
    case "history":
      return (
        <HistoryPage
          key={JSON.stringify([project.id, route.repo, route.sha, route.checkout])}
          repos={repos}
          defaultRepo={route.repo ?? project.stackRepoId}
          initialSha={route.sha}
          initialCheckout={route.checkout}
          tab={route.tab}
          changes={CommitFiles}
        />
      );
    case "agents":
      return <AgentsPage key={project.id} project={project} />;
    case "infra":
      return <InfraPage key={project.id} project={project} tab={route.tab} />;
    case "setup":
      return <SetupPage key={project.id} repos={repos} checkoutId={route.checkout} />;
    case "start":
      return <GetStartedPage signIn={LoginDialog} />;
  }
}
