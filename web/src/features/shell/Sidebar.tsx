import { Menu } from "@openai/apps-sdk-ui/components/Menu";
import { Bot, Check, ChevronsUpDown, Database, History, ListChecks, Rocket, Settings, type LucideIcon } from "lucide-react";
import type { Inbox, Project } from "../../api/types";
import { workGroups, workState } from "../../model/inbox";
import { routeHref, type Page, type Route } from "../../model/route";
import type { HeaderNav } from "../../ui/HeaderNav";
import { StateDot } from "../../ui/StateBadge";

const nav: { page: Page; label: string; icon: LucideIcon; to: Route }[] = [
  { page: "history", label: "History", icon: History, to: { page: "history", tab: "changes" } },
  { page: "agents", label: "Agents", icon: Bot, to: { page: "agents" } },
  { page: "infra", label: "Infra", icon: Database, to: { page: "infra", tab: "services" } },
  { page: "setup", label: "Set up", icon: ListChecks, to: { page: "setup" } },
];

// headerNav is the sidebar's pages and worktrees for the toolbars' chips:
// the same lists, words and links, so a folded sidebar loses no way on.
export function headerNav(
  route: Route,
  inbox: Inbox | undefined,
  words: { infra: { word: string } | null; setup: { word: string } | null },
): HeaderNav {
  return {
    pages: nav.map((n) => ({
      label: n.label,
      icon: n.icon,
      href: routeHref(n.to),
      current: route.page === n.page,
      word: n.page === "infra" || n.page === "setup" ? words[n.page]?.word : undefined,
    })),
    work: workGroups(inbox?.rows ?? []).map((g) => ({
      title: g.title,
      rows: g.rows.map((r) => {
        const state = workState(r);
        const on = route.page === "work" && route.checkout === r.checkoutId;
        return {
          id: r.checkoutId,
          branch: r.branch,
          href: routeHref(on ? route : { page: "work", checkout: r.checkoutId, tab: state.tab }),
          state: { label: state.label, tone: state.tone },
          note: state.note,
          current: on,
        };
      }),
    })),
  };
}

export function Sidebar({
  route,
  projects,
  project,
  onPickProject,
  inbox,
  infra,
  setup,
  sample,
  offline,
  showStart,
  onOpenSettings,
}: {
  route: Route;
  projects: Project[];
  project: Project | undefined;
  onPickProject: (id: string) => void;
  inbox: Inbox | undefined;
  infra: { word: string; tone: string } | null;
  setup: { word: string; tone: string } | null;
  // The client is the mock: the page shows sample data, not a runtime's.
  sample?: boolean;
  offline: boolean;
  // Get started is listed until the first repository is added, or while open.
  showStart?: boolean;
  onOpenSettings: () => void;
}) {
  const current = (on: boolean) => (on ? ({ "aria-current": "page" } as const) : {});
  return (
    <nav className="side" aria-label="Workspace">
      {/* The shell's round sidebar button floats over the room kept at the
          head's right end, beside the project. */}
      <div className="side-head">
        {!offline && project && (
          <ProjectSwitcher projects={projects} current={project} onPick={onPickProject} onSettings={onOpenSettings} />
        )}
      </div>

      <div className="side-nav">
        {showStart && (
          <a
            className={route.page === "start" ? "side-link is-on" : "side-link"}
            href={routeHref({ page: "start" })}
            {...current(route.page === "start")}
          >
            <Rocket className="icon" aria-hidden="true" />
            Get started
          </a>
        )}
        {nav.map((n) => {
          const on = route.page === n.page;
          return (
            <a key={n.page} className={on ? "side-link is-on" : "side-link"} href={routeHref(n.to)} {...current(on)}>
              <n.icon className="icon" aria-hidden="true" />
              {n.label}
              {!offline && n.page === "infra" && infra && <SideWord {...infra} />}
              {!offline && n.page === "setup" && setup && <SideWord {...setup} />}
            </a>
          );
        })}
      </div>

      {!offline &&
        workGroups(inbox?.rows ?? []).map((g) => (
          <section key={g.group} className="side-group" aria-label={g.title}>
            <span className="side-group-title t-label">{g.title}</span>
            {g.rows.map((r) => {
              const state = workState(r);
              const on = route.page === "work" && route.checkout === r.checkoutId;
              return (
                <a
                  key={r.checkoutId}
                  className={on ? "side-item is-on" : "side-item"}
                  href={routeHref(on ? route : { page: "work", checkout: r.checkoutId, tab: state.tab })}
                  title={r.branch}
                  {...current(on)}
                >
                  <StateDot label={state.label} tone={state.tone} />
                  <BranchName branch={r.branch} />
                  {state.note && (
                    <span className="t-meta" style={{ marginLeft: "auto", flex: "none" }}>
                      {state.note}
                    </span>
                  )}
                </a>
              );
            })}
          </section>
        ))}

      {/* The design's sidebar has no foot. The version and any update are in
          Settings; Settings itself is in the project menu, so it stays here
          only when there is no menu to hold it. */}
      {(offline || !project || sample) && (
        <div className="side-foot t-meta">
          {(offline || !project) && (
            <button type="button" className="side-foot-link" onClick={onOpenSettings}>
              <Settings className="icon icon-sm" aria-hidden="true" />
              Settings
            </button>
          )}
          {offline ? (
            <span className="tone-idle">runtime unreachable</span>
          ) : (
            sample && (
              <span className="tone-warn" title="No runtime is behind this page; its data is made up.">
                Sample data
              </span>
            )
          )}
        </div>
      )}
    </nav>
  );
}

// SideWord is a page's state beside its link, grey as the sidebar's other
// words: a service down or a repository to set up blocks no merge.
function SideWord({ word }: { word: string; tone: string }) {
  return (
    <span className="t-meta" style={{ marginLeft: "auto" }}>
      {word}
    </span>
  );
}

// BranchName greys a branch's prefix (feat/, fix/) so the name reads first.
function BranchName({ branch }: { branch: string }) {
  const cut = branch.lastIndexOf("/") + 1;
  return (
    <span className="ell">
      {cut > 0 && <span className="branch-prefix">{branch.slice(0, cut)}</span>}
      <span className="branch-name">{branch.slice(cut)}</span>
    </span>
  );
}

// ProjectSwitcher heads the sidebar: the current project, and a menu of the
// others. Projects change rarely, so they live here rather than in a header.
function ProjectSwitcher({
  projects,
  current,
  onPick,
  onSettings,
}: {
  projects: Project[];
  current: Project;
  onPick: (id: string) => void;
  onSettings: () => void;
}) {
  const repos = (n: number) => (n === 1 ? "1 repository" : `${n} repositories`);
  return (
    <Menu>
      <Menu.Trigger>
        <button type="button" className="side-project" aria-label={`Project ${current.name}, switch project`}>
          <span style={{ display: "flex", flexDirection: "column", minWidth: 0 }}>
            <span className="t-strong ell">{current.name}</span>
            <span className="t-meta">{repos(current.repoIds.length)}</span>
          </span>
          <ChevronsUpDown className="icon" aria-hidden="true" />
        </button>
      </Menu.Trigger>
      <Menu.Content align="start" minWidth={256}>
        {projects.map((p) => (
          <Menu.Item key={p.id} onSelect={() => onPick(p.id)}>
            <span className="row" style={{ width: "100%" }}>
              <span className="ell" style={{ flex: "1 1 auto" }}>
                {p.name}
              </span>
              <span className="t-meta">{repos(p.repoIds.length)}</span>
              {p.id === current.id ? <Check className="icon icon-sm" aria-label="Current" /> : <span className="icon icon-sm" />}
            </span>
          </Menu.Item>
        ))}
        <Menu.Separator />
        <Menu.Item onSelect={onSettings}>
          <span className="row" style={{ width: "100%" }}>
            <span style={{ flex: "1 1 auto" }}>Settings…</span>
            <kbd className="t-meta">⌘,</kbd>
          </span>
        </Menu.Item>
      </Menu.Content>
    </Menu>
  );
}
