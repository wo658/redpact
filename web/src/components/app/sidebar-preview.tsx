import { useState } from "react";
import type { ReactNode } from "react";
import { SidebarProvider } from "@/components/ui/sidebar";
import { TooltipProvider } from "@/components/ui/tooltip";
import { AppSidebar, MenuToggle } from "./app-sidebar";

import { isMerged, type Navigation, type Tree, type Workspace, type Scope } from "./navigation";

const projects: Workspace[] = [
  { id: "0", name: "Redpact", repos: [{ id: "0", known: true, name: "redpact" }] },
  { id: "1", name: "Web console", repos: [] },
];

export function SidebarPreview({ trees, collapsed = false, children }: { trees: Tree[]; collapsed?: boolean; children?: ReactNode }) {
  const [project, setProject] = useState(projects[0]);
  const [tree, setTree] = useState<Tree | undefined>(trees[0]);
  const [page, setPage] = useState<Navigation["page"]>("Work");
  const [dark, setDark] = useState(() => document.documentElement.classList.contains("dark"));
  const [scope, setScope] = useState<Scope>("Unmerged");
  const items = project.id === "0" ? trees.filter((t) => scope === "All" || !isMerged(t)) : [];
  return (
    <TooltipProvider>
      <SidebarProvider
        defaultOpen={!collapsed}
        className="h-dvh overflow-hidden md:max-lg:[--sidebar-width:12rem] lg:[--sidebar-width:15rem]"
      >
        <AppSidebar
          scope={scope}
          onScope={setScope}
          page={page}
          tree={tree}
          trees={items}
          navigate={(next, item) => {
            setPage(next);
            setTree(item ?? (next === "Inbox" ? items[0] : undefined));
          }}
          loading={false}
          projects={projects}
          project={project}
          onProject={(id) => {
            setProject(projects.find((p) => p.id === id) ?? projects[0]);
            setTree(id === "0" ? trees[0] : undefined);
            setPage("Work");
          }}
          dark={dark}
          onDark={(value) => {
            document.documentElement.classList.toggle("dark", value);
            setDark(value);
          }}
        />
        <div className="min-w-0 flex-1 bg-background">
          {children ?? (
            <header className="flex h-11 items-center gap-2 border-b px-3 text-muted-foreground">
              <MenuToggle />
              {page === "Git Graph" ? page : tree?.branch}
            </header>
          )}
        </div>
      </SidebarProvider>
    </TooltipProvider>
  );
}
