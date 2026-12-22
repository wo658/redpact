import { Reviews } from "./reviews";

import { useCallback, useEffect, useState } from "react";
import { ArrowUpCircle, ChevronDown, Keyboard, Search, SlidersHorizontal } from "lucide-react";
import type { View } from "@/api/generated/setup";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription } from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { SidebarTrigger } from "@/components/ui/sidebar";

import { ProjectSettings } from "./project-tools";
import { useResource, type Read, type Write } from "./resource";
import { shortcutLabel, useShortcuts } from "@/hooks/use-shortcuts";
import { ShortcutHelp } from "./shortcut-help";
import { Sidebar, SidebarContent, useSidebar } from "@/components/ui/sidebar";
import { label, pages, pageNames, type Navigation, type Workspace, type Tree } from "./navigation";

const previewRead: Read = async () => ({ tests: [] });

// What each dialog of the sidebar is for, read out by screen readers.
const panels = {
  Search: "Pages and worktrees",
  Settings: "Appearance, repositories and tests",
  "Keyboard shortcuts": "Keys and what they do",
};

type Props = Navigation & {
  read?: Read;
  write?: Write;
  onConnected?: (projectId: string) => void;
  loading: boolean;
  projects: Workspace[];
  project?: Workspace;
  onProject: (id: string) => void;
  dark: boolean;
  onDark: (value: boolean) => void;
};

export function AppSidebar({
  page,
  scope,
  onScope,
  read,
  write,
  onConnected,
  tree,
  loading,
  projects,
  project,
  onProject,
  trees,
  navigate,
  dark,
  onDark,
}: Props) {
  const [panel, setPanel] = useState<keyof typeof panels | null>(null);
  const [section, setSection] = useState("general");
  // The runtime looks for a new release once a day; this only reads what it found.
  const update = useResource<View>(read ?? previewRead, "runtime/update", 0).data;
  const [query, setQuery] = useState("");
  const search = useCallback(() => {
    setQuery("");
    setPanel("Search");
  }, []);
  useEffect(() => {
    function shortcut(event: KeyboardEvent) {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        search();
      }
    }
    window.addEventListener("keydown", shortcut);
    return () => window.removeEventListener("keydown", shortcut);
  }, [search]);
  useShortcuts({ "?": () => setPanel("Keyboard shortcuts") });
  const { setOpenMobile } = useSidebar();
  function select(next: Navigation["page"], selected?: Tree) {
    navigate(next, selected);
    setOpenMobile(false);
  }
  const options = [
    ...pageNames.map((name) => ({
      id: "page-" + name,
      text: name === "Inbox" ? "Worktrees" : name,
      detail: "Page",
      go: () => select(name),
    })),
    ...trees.map((t) => ({ id: t.checkoutId, text: label(t), detail: t.repo, go: () => select("Work", t) })),
  ].filter((o) => (o.text + " " + o.detail).toLowerCase().includes(query.trim().toLowerCase()));
  function choose(go: () => void) {
    setPanel(null);
    go();
  }
  return (
    <>
      <Sidebar>
        <div className="flex h-11 shrink-0 items-center gap-1 px-3">
          <div className="mr-auto min-w-0">
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="ghost"
                  disabled={!projects.length}
                  aria-label={"Switch project, " + (project?.name ?? "No project")}
                  className="max-w-full px-2 text-sm font-semibold"
                >
                  <span className="truncate">{project?.name ?? "Redpact"}</span>
                  <ChevronDown className="ml-auto text-muted-foreground" aria-hidden="true" data-icon="inline-end" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent>
                <DropdownMenuRadioGroup
                  value={project?.id}
                  onValueChange={(id) => {
                    onProject(id);
                    setOpenMobile(false);
                  }}
                >
                  {projects.map((p) => (
                    <DropdownMenuRadioItem value={p.id} key={p.id}>
                      <span className="truncate">{p.name}</span>
                    </DropdownMenuRadioItem>
                  ))}
                </DropdownMenuRadioGroup>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
          <Button
            size="icon-sm"
            aria-label="Settings"
            variant="ghost"
            onClick={() => {
              setSection("general");
              setPanel("Settings");
            }}
          >
            <SlidersHorizontal />
          </Button>
          <Button
            size="icon-sm"
            aria-label="Search"
            title={"Search (" + shortcutLabel("mod+K") + ")"}
            variant="outline"
            className="rounded-full"
            onClick={search}
          >
            <Search />
          </Button>
        </div>
        <SidebarContent className="gap-3 px-3 pt-1">
          {project && (
            <nav aria-label="Project pages" className="flex flex-col gap-0.5 border-b pb-3">
              {(["Git Graph", "Infrastructure"] as const).map((name) => {
                const Icon = pages[name];
                return (
                  <Button
                    key={name}
                    variant="ghost"
                    size="sm"
                    className="w-full justify-start gap-2 px-2 aria-current:bg-foreground/8"
                    aria-current={page === name ? "page" : undefined}
                    onClick={() => select(name)}
                  >
                    <Icon className="text-muted-foreground" />
                    {name}
                  </Button>
                );
              })}
            </nav>
          )}
          <div className="flex items-center justify-between pl-2">
            <h2 className="text-xs font-medium text-muted-foreground">Worktrees</h2>
            <Button
              size="icon-sm"
              variant="ghost"
              className="text-muted-foreground"
              aria-label="Keyboard shortcuts"
              title="Keyboard shortcuts (?)"
              onClick={() => setPanel("Keyboard shortcuts")}
            >
              <Keyboard />
            </Button>
          </div>
          {!project && !loading ? null : loading && !trees.length ? (
            <p>Loading worktrees…</p>
          ) : (
            <Reviews scope={scope} onScope={onScope} key={project?.id} trees={trees} selected={tree} select={(t) => select("Work", t)} />
          )}
        </SidebarContent>
        {update?.available && !update.updating && (
          <div className="shrink-0 px-3 pb-3">
            <Button
              variant="ghost"
              size="sm"
              className="w-full justify-start gap-2 px-2 text-primary"
              title={update.latest ? "Redpact " + update.latest : undefined}
              onClick={() => {
                setSection("machine");
                setPanel("Settings");
              }}
            >
              <ArrowUpCircle />
              Update available
            </Button>
          </div>
        )}
      </Sidebar>
      <Dialog
        open={!!panel}
        onOpenChange={(open) => {
          if (!open) {
            setPanel(null);
          }
        }}
      >
        <DialogContent
          // Settings keeps one size, so switching sections never moves the window.
          className={
            panel === "Settings" ? "h-[min(40rem,85dvh)] grid-rows-[auto_minmax(0,1fr)] gap-0 overflow-hidden p-0 sm:max-w-3xl" : undefined
          }
        >
          <DialogHeader className={panel === "Settings" ? "border-b p-4" : undefined}>
            <DialogTitle>{panel}</DialogTitle>
            <DialogDescription className="sr-only">{panel && panels[panel]}</DialogDescription>
          </DialogHeader>
          {panel === "Keyboard shortcuts" && <ShortcutHelp />}
          {panel === "Settings" && (
            <ProjectSettings
              key={project?.id}
              initialSection={section}
              project={project}
              trees={trees}
              read={read ?? previewRead}
              write={write}
              dark={dark}
              onDark={onDark}
              onConnected={
                onConnected
                  ? (id) => {
                      setPanel(null);
                      setOpenMobile(false);
                      onConnected(id);
                    }
                  : undefined
              }
            />
          )}
          {panel === "Search" && (
            <>
              <Input
                aria-label="Search pages and worktrees"
                placeholder="Search pages and worktrees"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.nativeEvent.isComposing && options[0]) {
                    choose(options[0].go);
                  }
                }}
              />
              <div className="flex max-h-[50dvh] flex-col gap-1 overflow-auto">
                {options.map((o) => (
                  <Button key={o.id} variant="ghost" className="w-full justify-between" onClick={() => choose(o.go)}>
                    <span className="truncate">{o.text}</span>
                    <span className="max-w-1/2 truncate text-xs text-muted-foreground">{o.detail}</span>
                  </Button>
                ))}
                {!options.length && <p className="text-sm text-muted-foreground">No matches</p>}
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}

export function MenuToggle() {
  const { open, openMobile, isMobile } = useSidebar();
  return (
    <SidebarTrigger
      aria-label="Toggle sidebar"
      aria-expanded={isMobile ? openMobile : open}
      className="shrink-0 text-muted-foreground hover:text-foreground aria-expanded:not-hover:bg-transparent aria-expanded:not-hover:text-muted-foreground"
    />
  );
}
