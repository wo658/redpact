// Adapted from ln-dev7/circle, components/common/reviews (MIT, licenses/circle.txt).
import { useState, type ReactNode } from "react";
import { ChevronDown, GitPullRequest, GitMerge, ListFilter, GitPullRequestClosed, GitPullRequestDraft } from "lucide-react";
import { shortcutLabel, useHeld, useShortcuts } from "@/hooks/use-shortcuts";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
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

function ReviewGroup({
  label,
  count,
  open,
  onToggle,
  children,
}: {
  label: string;
  count: number;
  open: boolean;
  onToggle: () => void;
  children: ReactNode;
}) {
  return (
    <div className="mt-3">
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={open}
        className="flex w-full items-center gap-1 px-2 py-1.5 text-[13px] font-medium text-muted-foreground hover:text-foreground"
      >
        {label}
        <span className="font-normal opacity-70">{count}</span>
        <ChevronDown className={open ? "size-3" : "size-3 -rotate-90"} />
      </button>
      {open && children}
    </div>
  );
}
function ReviewRow({
  review,
  selected,
  multiple,
  hint,
  select,
}: {
  review: Tree;
  // hint is the shortcut that opens the row, shown in place of its date.
  hint?: string;
  selected: boolean;
  multiple: boolean;
  select: (t: Tree) => void;
}) {
  const name = (multiple ? review.repo + " / " : "") + branchLabel(review);
  const date = review.updatedAt || review.report?.submittedAt;
  return (
    <button
      aria-label={name}
      title={name}
      aria-current={selected || undefined}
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
      {hint && <kbd className="shrink-0 font-sans text-xs text-muted-foreground">{hint}</kbd>}
      {date && !hint && (
        <time className="hidden shrink-0 text-xs text-muted-foreground group-aria-current/row:text-foreground lg:inline" dateTime={date}>
          {new Date(date).toLocaleDateString("en-US", { month: "short", day: "numeric" })}
        </time>
      )}
    </button>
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
  const held = useHeld("mod");

  const multiple = new Set(trees.map((t) => t.repoId)).size > 1;
  const items = trees.filter((t) => [t.repo, t.title, branchLabel(t), t.base].join(" ").toLowerCase().includes(query.trim().toLowerCase()));
  const sections = Object.entries(groups).map(([key, title]) => ({ key, title, rows: items.filter((t) => sidebarGroup(t) === key) }));
  const numbered = sections.flatMap(({ key, rows }) => (folded.includes(key) ? [] : rows)).slice(0, 9);
  useShortcuts(Object.fromEntries(numbered.map((t, i) => ["mod+" + (i + 1), () => select(t)])));
  function hint(tree: Tree) {
    const index = held ? numbered.indexOf(tree) : -1;
    return index < 0 ? undefined : shortcutLabel("mod+" + (index + 1));
  }
  return (
    <section aria-label="Worktree list">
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
            count={rows.length}
            open={!folded.includes(key)}
            onToggle={() => setFolded((keys) => (keys.includes(key) ? keys.filter((k) => k !== key) : [...keys, key]))}
          >
            {rows.map((t) => (
              <ReviewRow
                key={t.checkoutId}
                review={t}
                selected={selected?.checkoutId === t.checkoutId}
                multiple={multiple}
                hint={hint(t)}
                select={select}
              />
            ))}
          </ReviewGroup>
        ) : null,
      )}
    </section>
  );
}
