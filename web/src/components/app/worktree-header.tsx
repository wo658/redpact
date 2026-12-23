// Adapted from ln-dev7/circle (MIT, licenses/circle.txt).
import {
  ChevronRight,
  Ellipsis,
  Play,
  History,
  SquareTerminal,
  FolderOpen,
  GitBranch,
  Copy,
  MessageSquareDiff,
  Trash2,
} from "lucide-react";
import { VerdictBadge } from "@/components/work/worktree-list";
import { Button } from "@/components/ui/button";
import { MenuToggle } from "./app-sidebar";
import { BranchTooltip } from "./branch-tooltip";
import { ReviewIcon } from "./reviews";
import { label, type Tree } from "./navigation";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu";
export function WorktreeHeader({
  tree,
  files,
  busy,
  running,
  runDisabled = false,
  base,
  status,
  canRemove,
  runAll,
  onHistory,
  onReveal,
  onCopy,
  onRemove,
  onRequestChanges,
}: {
  tree: Tree;
  files?: { insertions: number; deletions: number };
  busy: boolean;
  running: boolean;
  runDisabled?: boolean;
  base?: string | null;
  status?: string;
  canRemove: boolean;
  runAll: () => void;
  onHistory: () => void;
  onReveal: () => void;
  onCopy: (value: string, notice: string) => void;
  onRemove: () => void;
  // onRequestChanges, when set, records changes asked of the report under review.
  onRequestChanges?: () => void;
}) {
  return (
    <header aria-label="Worktree" className="flex h-11 shrink-0 items-center gap-2 border-b px-3 text-[13px]">
      <MenuToggle />
      <span className="max-w-24 truncate text-muted-foreground sm:max-w-36" title={tree.repo}>
        {tree.repo}
      </span>
      <ChevronRight className="size-3 shrink-0 text-muted-foreground" />
      <ReviewIcon tree={tree} />
      <BranchTooltip branch={label(tree)}>
        <span className="truncate font-medium">{tree.title || label(tree)}</span>
      </BranchTooltip>
      {files && (
        <span className="hidden shrink-0 gap-1.5 text-xs sm:flex">
          <span className="text-success">+{files.insertions}</span>
          <span className="text-destructive">−{files.deletions}</span>
        </span>
      )}
      {base && (
        <span title={"Merge into " + base} className="hidden max-w-40 truncate text-xs text-muted-foreground sm:inline">
          Into <code>{base}</code>
        </span>
      )}
      {status && (
        <span role="status" className="ml-auto shrink-0 text-xs text-muted-foreground">
          {status === "Ready" || status === "Blocked" || status === "Stale" || status === "Unverified" ? (
            <VerdictBadge
              state={status === "Ready" ? "ready" : status === "Blocked" ? "blocked" : status === "Stale" ? "stale" : "unverified"}
            />
          ) : (
            status
          )}
        </span>
      )}
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            disabled={busy}
            variant="ghost"
            size="icon-sm"
            className={status ? "aria-expanded:bg-accent" : "ml-auto aria-expanded:bg-accent"}
            aria-label="More actions"
          >
            <Ellipsis />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align="end"
          sideOffset={6}
          className="w-56 rounded-xl p-1 shadow-md [&_[role=menuitem]]:min-h-8 [&_[role=menuitem]]:rounded-lg"
        >
          <DropdownMenuItem disabled={running || runDisabled} onSelect={runAll}>
            <Play />
            Run all tests
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={onHistory}>
            <History />
            View run history
          </DropdownMenuItem>
          {onRequestChanges && (
            <DropdownMenuItem onSelect={onRequestChanges}>
              <MessageSquareDiff />
              Request changes
            </DropdownMenuItem>
          )}
          <DropdownMenuSeparator />
          <DropdownMenuItem
            disabled={!tree.path}
            onSelect={() => {
              window.location.href = "vscode://file" + tree.path.split("/").map(encodeURIComponent).join("/");
            }}
          >
            <SquareTerminal />
            Open in editor
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={() => onReveal()}>
            <FolderOpen />
            Open in Finder
          </DropdownMenuItem>
          <DropdownMenuItem disabled={!tree.branch} onSelect={() => onCopy(tree.branch, "Branch name copied.")}>
            <GitBranch />
            Copy branch name
          </DropdownMenuItem>
          <DropdownMenuItem disabled={!tree.path} onSelect={() => onCopy(tree.path, "Worktree path copied.")}>
            <Copy />
            Copy worktree path
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem variant="destructive" disabled={!canRemove} onSelect={onRemove}>
            <Trash2 />
            Remove from Redpact
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </header>
  );
}
