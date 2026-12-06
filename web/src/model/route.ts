// The app's pages as URL hashes (#/work/<checkout>/tests). A hash needs no
// help from the runtime's server, and a reload or a shared link opens the
// same page. Anything unknown opens History.

export const workTabs = ["report", "tests", "changes"] as const;
export const historyTabs = ["commit", "changes", "tree"] as const;
export const agentsTabs = ["runs", "skills", "permissions"] as const;
export const infraTabs = ["services", "architecture"] as const;
export const settingsTabs = ["repository", "app"] as const;

export type WorkTab = (typeof workTabs)[number];
export type HistoryTab = (typeof historyTabs)[number];
export type AgentsTab = (typeof agentsTabs)[number];
export type InfraTab = (typeof infraTabs)[number];
export type SettingsTab = (typeof settingsTabs)[number];

export type Route =
  // file: on the Changes tab, the changed file to open, as a report links it.
  | { page: "work"; checkout: string; tab: WorkTab; file?: string; run?: string }
  | { page: "history"; tab: HistoryTab; repo?: string; sha?: string; checkout?: string }
  | { page: "agents"; tab: AgentsTab }
  | { page: "infra"; tab: InfraTab }
  | { page: "setup"; checkout?: string }
  | { page: "settings"; tab: SettingsTab }
  | { page: "start" };

export type Page = Route["page"];

// tabOf picks a known tab, or the first one.
function tabOf<T extends string>(tabs: readonly T[], raw: string | undefined): T {
  return tabs.find((t) => t === raw) ?? tabs[0];
}

function decode(part: string): string {
  try {
    return decodeURIComponent(part);
  } catch {
    return part;
  }
}

export function parseRoute(hash: string): Route {
  const [page, a, b, c, id] = hash.replace(/^#\/?/, "").split("/").map(decode);
  switch (page) {
    case "work": {
      if (!a) {
        return { page: "history", tab: "commit" };
      }
      const tab = tabOf(workTabs, b);
      if (tab === "tests" && c === "run" && id) {
        return { page, checkout: a, tab, run: id };
      }
      return tab === "changes" && c ? { page, checkout: a, tab, file: c } : { page, checkout: a, tab };
    }
    case "history":
      return {
        page,
        tab: tabOf(historyTabs, a),
        ...(b && c === "worktree" && id ? { repo: b, checkout: id } : b && c ? { repo: b, sha: c } : {}),
      };
    case "agents":
      return { page, tab: tabOf(agentsTabs, a) };
    case "infra":
      return { page, tab: tabOf(infraTabs, a) };
    case "setup":
      return a ? { page, checkout: a } : { page };
    case "settings":
      return { page, tab: tabOf(settingsTabs, a) };
    case "start":
      return { page };
    default:
      return { page: "history", tab: "commit" };
  }
}

export function routeHref(r: Route): string {
  switch (r.page) {
    case "work":
      if (r.tab === "tests" && r.run) {
        return `#/work/${encodeURIComponent(r.checkout)}/tests/run/${encodeURIComponent(r.run)}`;
      }
      return `#/work/${encodeURIComponent(r.checkout)}/${r.tab}` + (r.tab === "changes" && r.file ? `/${encodeURIComponent(r.file)}` : "");
    case "history":
      if (r.repo && r.checkout) {
        return `#/history/${r.tab}/${encodeURIComponent(r.repo)}/worktree/${encodeURIComponent(r.checkout)}`;
      }
      return `#/history/${r.tab}` + (r.repo && r.sha ? `/${encodeURIComponent(r.repo)}/${encodeURIComponent(r.sha)}` : "");
    case "agents":
    case "infra":
    case "settings":
      return `#/${r.page}/${r.tab}`;
    case "setup":
      return r.checkout ? `#/setup/${encodeURIComponent(r.checkout)}` : "#/setup";
    default:
      return `#/${r.page}`;
  }
}
