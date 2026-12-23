// Adapted from ln-dev7/circle, components/common/reviews (MIT, licenses/circle.txt).
import { useRef, useState } from "react";
import { ChevronDown, GitPullRequest, GitMerge, ListFilter, GitPullRequestClosed, GitPullRequestDraft } from "lucide-react";
import { useShortcuts } from "@/hooks/use-shortcuts";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { BranchTooltip } from "./branch-tooltip";
import { label as branchLabel, type Tree, type Scope, isMerged } from "./navigation";

const groups = {
  needs_you: "Needs review",
  blocked: "Blocked",
  in_progress: "In progress",
  unsubmitted: "Unsubmitted",
  idle: "Idle",
  pr_open: "Open PRs",
  done: "Merged",
} satisfies Record<Tree["group"] | "pr_open", string>;

// Redpact finishes delivery when a PR opens, before the branch is merged.
function sidebarGroup(tree: Tree) {
  if (tree.group === "done" && !isMerged(tree)) {
    return "pr_open";
  }
  return tree.group;
}

export function ReviewIcon({ tree }: { tree: Tree }) {
  if (sidebarGroup(tree) === "done") {
    return <GitMerge aria-hidden="true" className="size-4 shrink-0 text-primary" />;
  }
  if (tree.group === "blocked") {
    return <GitPullRequestClosed aria-hidden="true" className="size-4 shrink-0 text-destructive" />;
  }
  if (tree.group === "needs_you" || sidebarGroup(tree) === "pr_open") {
    return <GitPullRequest aria-hidden="true" className="size-4 shrink-0 text-success" />;
  }
  return <GitPullRequestDraft aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />;
}

// A group draws this many rows at a time, so thousands of worktrees do not slow the sidebar.
const pageSize = 50;

function ReviewGroup({
  label,
  rows,
  open,
  onToggle,
  selected,
  multiple,
  select,
}: {
  label: string;
  rows: Tree[];
  open: boolean;
  onToggle: () => void;
  selected?: Tree;
  multiple: boolean;
  select: (t: Tree) => void;
}) {
  const [limit, setLimit] = useState(pageSize);
  const isSelected = (t: Tree) => t.checkoutId === selected?.checkoutId;
  // The selected worktree stays in the list even when it is past the limit.
  const shown = rows.filter((t, i) => i < limit || isSelected(t));
  const next = rows.slice(limit, limit + pageSize).filter((t) => !isSelected(t)).length;
  return (
    <div className="mt-3">
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={open}
        className="flex w-full items-center gap-1 px-2 py-1.5 text-[13px] font-medium text-muted-foreground hover:text-foreground"
      >
        {label}
        <span className="font-normal opacity-70">{rows.length}</span>
        <ChevronDown className={open ? "size-3" : "size-3 -rotate-90"} />
      </button>
      {open && shown.map((t) => <ReviewRow key={t.checkoutId} review={t} selected={isSelected(t)} multiple={multiple} select={select} />)}
      {open && next > 0 && (
        <Button
          variant="ghost"
          size="sm"
          className="w-full justify-start px-2 text-[13px] font-normal text-muted-foreground"
          aria-label={"Show " + next + " more in " + label}
          onClick={() => setLimit(limit + pageSize)}
        >
          Show {next} more
        </Button>
      )}
    </div>
  );
}
function ReviewRow({
  review,
  selected,
  multiple,
  select,
}: {
  review: Tree;
  selected: boolean;
  multiple: boolean;
  select: (t: Tree) => void;
}) {
  const name = (multiple ? review.repo + " / " : "") + branchLabel(review);
  const date = review.updatedAt || review.report?.submittedAt;
  return (
    <BranchTooltip branch={name} side="right">
      <button
        aria-label={name}
        aria-current={selected || undefined}
        data-checkout={review.checkoutId}
        type="button"
        onClick={() => select(review)}
        className="group/row flex w-full items-center gap-2 rounded-lg px-2 py-2 text-left text-[13px] transition-colors hover:bg-foreground/5 aria-current:bg-foreground/8"
      >
        <ReviewIcon tree={review} />
        <span className="min-w-0 flex-1">
          <span className="block truncate">{review.title || branchLabel(review)}</span>
          {multiple && (
            <span className="block truncate text-xs text-muted-foreground group-aria-current/row:text-foreground">{review.repo}</span>
          )}
        </span>
        {date && (
          <time className="hidden shrink-0 text-xs text-muted-foreground group-aria-current/row:text-foreground lg:inline" dateTime={date}>
            {new Date(date).toLocaleDateString("en-US", { month: "short", day: "numeric" })}
          </time>
        )}
      </button>
    </BranchTooltip>
  );
}
export function Reviews({
  trees,
  selected,
  select,
  scope,
  onScope,
}: {
  scope: Scope;
  onScope: (scope: Scope) => void;
  trees: Tree[];
  selected?: Tree;
  select: (t: Tree) => void;
}) {
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState(false);
  const [folded, setFolded] = useState<string[]>([]);
  const list = useRef<HTMLElement>(null);

  const multiple = new Set(trees.map((t) => t.repoId)).size > 1;
  const items = trees.filter((t) => [t.repo, t.title, branchLabel(t), t.base].join(" ").toLowerCase().includes(query.trim().toLowerCase()));
  const sections = Object.entries(groups).map(([key, title]) => ({ key, title, rows: items.filter((t) => sidebarGroup(t) === key) }));
  const shown = sections.flatMap(({ key, rows }) => (folded.includes(key) ? [] : rows));
  function step(by: 1 | -1) {
    const next = shown[shown.findIndex((t) => t.checkoutId === selected?.checkoutId) + by];
    if (!next) {
      return;
    }
    select(next);
    list.current?.querySelector('[data-checkout="' + CSS.escape(next.checkoutId) + '"]')?.scrollIntoView({ block: "nearest" });
  }
  useShortcuts({ j: () => step(1), k: () => step(-1) });
  return (
    <section ref={list} aria-label="Worktree list">
      <div className="flex items-center gap-1.5">
        {(["Unmerged", "All"] as const).map((name) => (
          <Button
            key={name}
            size="sm"
            variant="outline"
            className="rounded-full px-2.5 text-[13px] aria-pressed:border-transparent aria-pressed:bg-foreground/8 aria-pressed:shadow-none"
            aria-pressed={scope === name}
            onClick={() => onScope(name)}
          >
            {name}
          </Button>
        ))}
        <Button
          className="ml-auto"
          aria-label="Filter worktrees"
          aria-expanded={filter}
          size="icon-sm"
          variant="ghost"
          onClick={() => {
            setFilter(!filter);
            setQuery("");
          }}
        >
          <ListFilter />
        </Button>
      </div>
      {filter && (
        <Input
          className="mt-2"
          type="search"
          placeholder="Filter worktrees…"
          aria-label="Filter worktrees"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
        />
      )}
      {!items.length && (trees.length > 0 || query) && <p className="p-2 text-sm text-muted-foreground">No matching worktrees</p>}
      {sections.map(({ key, title, rows }) =>
        rows.length ? (
          <ReviewGroup
            key={key}
            label={title}
            rows={rows}
            open={!folded.includes(key)}
            onToggle={() => setFolded((keys) => (keys.includes(key) ? keys.filter((k) => k !== key) : [...keys, key]))}
            selected={selected}
            multiple={multiple}
            select={select}
          />
        ) : null,
      )}
    </section>
  );
}
