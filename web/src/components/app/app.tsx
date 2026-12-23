import { Toaster } from "@/components/ui/sonner";
import { InlineAlert } from "@/components/ui/alert";
import { pointerFocus } from "@/lib/pointer-focus";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { ArchivedReport } from "./review-overview";
import type { View } from "@/api/generated/report";
import type { Graph } from "@/api/generated/git";
import { SidebarProvider } from "@/components/ui/sidebar";
import { TooltipProvider } from "@/components/ui/tooltip";
import type { Checkout } from "@/api/generated/evidence";
import { Button } from "@/components/ui/button";
import { createChatStore } from "./chat-panel";
import { ConnectRepository, Infrastructure } from "./project-tools";
import { Spinner } from "@/components/ui/spinner";

import { PageHeader } from "./page-header";
import { AppSidebar } from "./app-sidebar";
import { GitGraph } from "./git-graph";
import { isMerged, type Scope, type Workspace, type Tree, type Navigation } from "./navigation";

import { ReviewDetail } from "./review-detail";
import { reloadWhenIdle, takeResume, type Resume } from "./resume";
import { applyTextSize, savedTextSize } from "./text-size";
import { watchInbox, readApi, writeApi, useResource, type Read, type Write } from "./resource";
const escapeId = encodeURIComponent;
function linkedResource() {
  return /^#\/((?:runs|reports)\/[A-Za-z0-9_-]+)$/.exec(window.location.hash)?.[1] ?? "";
}

const projectKey = "redpact.project";

// The tab's own project comes first, so a reload does not follow what another
// tab opened; a new tab starts on the project opened last.
function savedProject() {
  try {
    return sessionStorage.getItem(projectKey) ?? localStorage.getItem(projectKey) ?? "";
  } catch {
    // Browser storage can be unavailable in private sessions.
    return "";
  }
}

function saveProject(id: string) {
  try {
    sessionStorage.setItem(projectKey, id);
    localStorage.setItem(projectKey, id);
  } catch {
    // Keep the project for this session even when storage is disabled.
  }
}

function initialDark(runtime: boolean) {
  if (runtime) {
    try {
      const theme = localStorage.getItem("redpact.theme");
      if (theme) {
        return theme === "dark";
      }
    } catch {
      // Browser storage can be unavailable in private sessions.
    }
  }
  return document.documentElement.classList.contains("dark");
}

export function App({ read = readApi, write = writeApi, initialCheckout = "" }: { read?: Read; write?: Write; initialCheckout?: string }) {
  const [revision, setRevision] = useState(0);
  const [resume, setResume] = useState(() => (read === readApi ? takeResume() : undefined));
  const [chatStore] = useState(() => createChatStore(resume?.chats));
  const place = useRef<Omit<Resume, "chats" | "tab" | "chat">>(undefined);
  const view = useRef({ tab: "", chat: false });
  const onView = useCallback((tab: string, chat: boolean) => {
    view.current = { tab, chat };
  }, []);
  const refresh = useCallback(() => setRevision((n) => n + 1), []);
  useEffect(() => {
    if (read !== readApi) {
      return;
    }
    let giveUp: (() => void) | undefined;
    const stop = watchInbox(refresh, () => {
      giveUp?.();
      giveUp = reloadWhenIdle(() => ({ ...place.current!, ...view.current, chats: chatStore.snapshot() }));
    });
    return () => {
      stop();
      giveUp?.();
    };
  }, [read, refresh, chatStore]);
  const [filter, setFilter] = useState<Scope>(resume?.filter ?? "Unmerged");
  const [link, setLink] = useState(linkedResource);
  useEffect(() => {
    function onHash() {
      setLink(linkedResource());
    }
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);
  const runId = link.startsWith("runs/") ? link.slice(5) : "";
  const linked = useResource<View | { checkoutId: string }>(read, link, revision);
  const owner = useResource<Checkout>(read, linked.data?.checkoutId ? "checkouts/" + escapeId(linked.data.checkoutId) : "", revision);
  const [projectId, setProjectId] = useState(() => resume?.projectId || (read === readApi ? savedProject() : ""));
  useEffect(() => {
    if (read === readApi && projectId) {
      saveProject(projectId);
    }
  }, [read, projectId]);
  const [repoId, setRepoId] = useState(resume?.repoId ?? "");
  const [page, setPage] = useState<Navigation["page"]>(resume?.page ?? (initialCheckout ? "Work" : "Inbox"));
  const [checkout, setCheckout] = useState(resume?.checkout ?? initialCheckout);
  useEffect(() => {
    place.current = { projectId, repoId, page, checkout, filter };
  }, [projectId, repoId, page, checkout, filter]);
  const [dark, setDark] = useState(() => initialDark(read === readApi));
  useLayoutEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
  }, [dark]);
  useLayoutEffect(() => {
    if (read === readApi) {
      applyTextSize(savedTextSize());
    }
  }, [read]);
  const projects = useResource<Workspace[]>(read, "projects", revision);
  const project = link
    ? projects.data?.find((p) => p.id === owner.data?.projectId)
    : (projects.data?.find((p) => p.id === projectId) ?? projects.data?.[0]);
  // Hold the project shown first as if it were picked, so a change in the
  // list does not swap it for another.
  if (!link && !projectId && project) {
    setProjectId(project.id);
  }
  const scope = link ? "All" : filter;
  // The whole inbox, not ?scope=unmerged: the worktree being looked at stays
  // in Unmerged after it is merged, so its row has to arrive with the rest.
  const inbox = useResource<{ rows: Tree[] }>(read, project ? "projects/" + escapeId(project.id) + "/inbox" : "", revision);
  const trees = (inbox.data?.rows ?? []).filter((t) => scope === "All" || !isMerged(t) || t.checkoutId === checkout);
  const repos = project?.repos?.filter((r) => r.known) ?? [];
  const activePage = link ? "Work" : page;
  const tree = link
    ? trees.find((t) => t.checkoutId === linked.data?.checkoutId)
    : activePage === "Work" || activePage === "Inbox"
      ? (trees.find((t) => t.checkoutId === checkout) ?? trees[0])
      : undefined;
  // Hold the worktree shown first as if it were picked, so a merge does not
  // swap it for the next one in the list.
  if (!link && !checkout && tree) {
    setCheckout(tree.checkoutId);
  }
  const repo = repos.find((r) => r.id === (tree?.repoId ?? repoId)) ?? repos[0];
  const repoPath = repo ? "repos/" + escapeId(repo.id) : "";
  const graph = useResource<Graph>(read, repoPath && activePage === "Git Graph" ? repoPath + "/graph" : "", revision);
  function navigate(next: Navigation["page"], selected?: Tree) {
    if (link) {
      window.history.replaceState(window.history.state, "", window.location.pathname + window.location.search);
      setLink("");
      setFilter("All");
      setProjectId(project?.id ?? "");
    }
    setResume(undefined);
    setPage(next);
    setCheckout(selected?.checkoutId ?? "");
    if (selected) {
      setRepoId(selected.repoId);
    }
  }
  function switchProject(id: string) {
    navigate("Inbox");
    setFilter("Unmerged");
    setProjectId(id);
    setRepoId("");
  }
  function connected(id: string) {
    switchProject(id);
    refresh();
  }
  const resources = [projects, inbox, graph, linked, owner];
  const loading = resources.some((r) => r.loading && !r.data);
  const failed = resources.some((r) => r.failed && !r.data);
  function onScope(next: Scope) {
    if (next === scope) {
      return;
    }
    if (link || (next === "Unmerged" && tree && isMerged(tree))) {
      navigate("Inbox");
    }
    setFilter(next);
  }
  const navigation = { scope, onScope, page: activePage, tree, trees, navigate };
  function content() {
    if (projects.failed && !projects.data) {
      return <InlineAlert>Couldn’t load projects from Redpact.</InlineAlert>;
    }
    if (projects.loading && !projects.data) {
      return <Spinner />;
    }
    if (!runId && !loading && linked.data && "state" in linked.data && linked.data.state === "merged" && linked.data.summary) {
      return <ArchivedReport view={linked.data} />;
    }
    if (link) {
      return loading ? (
        <Spinner />
      ) : (
        <div className="flex flex-col items-start gap-3 p-5">
          <InlineAlert>Couldn’t open this {runId ? "run" : "report"} in its worktree.</InlineAlert>
          <Button variant="outline" onClick={() => navigate("Inbox")}>
            Back to worktrees
          </Button>
        </div>
      );
    }
    if (!project) {
      return <ConnectRepository write={write} onConnected={connected} />;
    }
    if (failed) {
      return <InlineAlert>Couldn’t load {page.toLowerCase()} for this project.</InlineAlert>;
    }
    if (loading) {
      return <Spinner />;
    }
    if (page === "Infrastructure") {
      return <Infrastructure project={project} read={read} write={write} revision={revision} />;
    }
    if (page !== "Git Graph") {
      return scope === "Unmerged" ? (
        <div className="flex flex-col items-center gap-3 py-16">
          <h2 className="font-medium">No unmerged worktrees</h2>
          <Button size="sm" variant="outline" onClick={() => onScope("All")}>
            Show all worktrees
          </Button>
        </div>
      ) : (
        <p>No worktrees</p>
      );
    }

    if (!repo) {
      return <p>No connected repositories</p>;
    }
    return graph.data && <GitGraph read={read} graph={graph.data} />;
  }
  return (
    <TooltipProvider>
      <Toaster theme={dark ? "dark" : "light"} />
      <SidebarProvider {...pointerFocus} className="h-dvh overflow-hidden md:max-lg:[--sidebar-width:12rem] lg:[--sidebar-width:15rem]">
        <AppSidebar
          {...navigation}
          loading={projects.loading || inbox.loading}
          projects={projects.data ?? []}
          project={project}
          onProject={switchProject}
          read={read}
          write={write}
          onConnected={connected}
          dark={dark}
          onDark={(value) => {
            if (read === readApi) {
              try {
                localStorage.setItem("redpact.theme", value ? "dark" : "light");
              } catch {
                // Apply the theme for this session even when storage is disabled.
              }
            }
            setDark(value);
          }}
        />

        <main className="min-w-0 flex-1 overflow-auto bg-background md:rounded-l-xl md:border-l">
          {tree ? (
            <ReviewDetail
              key={tree.checkoutId + ":" + link}
              chatStore={chatStore}
              initialTab={resume?.checkout === tree.checkoutId ? resume.tab : undefined}
              initialChat={resume?.checkout === tree.checkoutId && resume.chat}
              onView={onView}
              initialRunId={runId || undefined}
              onRefresh={refresh}
              tree={tree}
              read={read}
              write={write}
              onRemoved={() => {
                navigate("Inbox");
                setRevision((n) => n + 1);
              }}
            />
          ) : (
            <div className="flex h-full flex-col">
              <PageHeader
                title={link ? (runId ? "Test run" : "Work report") : page === "Git Graph" || page === "Infrastructure" ? page : "Worktrees"}
                context={
                  activePage === "Infrastructure"
                    ? project?.name
                    : activePage === "Git Graph" && repos.length === 1
                      ? repo?.name
                      : undefined
                }
                repos={activePage === "Git Graph" ? repos : []}
                repoId={repo?.id}
                onRepository={(id) => {
                  setRepoId(id);
                  setCheckout("");
                }}
                onRefresh={refresh}
              />
              <div
                className={
                  activePage === "Git Graph" && graph.data
                    ? "min-h-0 flex-1 overflow-hidden text-sm"
                    : activePage === "Infrastructure" && project && !loading && !failed
                      ? "min-h-0 flex-1 overflow-auto text-sm"
                      : "min-h-0 flex-1 overflow-auto p-5 text-sm"
                }
              >
                {content()}
              </div>
            </div>
          )}
        </main>
      </SidebarProvider>
    </TooltipProvider>
  );
}
