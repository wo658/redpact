import { useRef } from "react";
import { shortcutLabel, useHeld, useShortcuts } from "@/hooks/use-shortcuts";
import { Tooltip, TooltipTrigger, TooltipContent } from "@/components/ui/tooltip";
import { PageToolbar } from "./page-toolbar";
import { ChevronDown, ExternalLink, GitMerge, GitPullRequest, MousePointer2 } from "lucide-react";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import type { PROption } from "@/api/generated/api";
import { Button } from "@/components/ui/button";
import { TabsList, TabsTrigger } from "@/components/ui/tabs";
export const reviewTabs = ["Overview", "Diff", "Tests"];

export function ReviewToolbar({
  base,
  disabled,
  merging,
  chat,
  onMerge,
  onAgent,
  agentDisabled = false,
  retry = false,
  reason,
  how,
  pr,
  url,
}: {
  base?: string | null;
  disabled: boolean;
  merging: boolean;
  chat: boolean;
  retry?: boolean;
  onMerge: (how: DeliverHow) => void;
  onAgent: () => void;
  agentDisabled?: boolean;
  reason?: string;
  how?: DeliverHow;
  pr?: PROption;
  // url is the open pull request, which replaces the merge button.
  url?: string;
}) {
  const held = useHeld("alt");
  const actions = useRef<HTMLDivElement>(null);
  // The shortcut only moves to the merge control, or to the reason it is blocked: asking
  // to merge is the decision, so it takes a second, deliberate key.
  useShortcuts({
    "mod+Enter": () => {
      const control = actions.current?.firstElementChild;
      const target = "a, button:enabled, [tabindex]";
      const found = control?.matches(target) ? control : control?.querySelector(target);
      if (found instanceof HTMLElement) {
        found.focus();
      }
    },
  });
  return (
    <PageToolbar>
      <TabsList aria-label="Review">
        {reviewTabs.map((name, i) => {
          const shortcut = shortcutLabel("alt+" + (i + 1));
          return (
            <TabsTrigger key={name} value={name} title={name + " (" + shortcut + ")"} aria-keyshortcuts={"Alt+" + (i + 1)}>
              {name}
              {held && (
                <kbd className="absolute -bottom-3 left-1/2 -translate-x-1/2 rounded-sm bg-foreground px-1 font-sans text-[0.65rem] leading-4 text-background">
                  {shortcut}
                </kbd>
              )}
            </TabsTrigger>
          );
        })}
      </TabsList>
      <div ref={actions} role="group" aria-label="Worktree actions" className="ml-auto flex items-center gap-2">
        {url ? (
          <Button size="sm" variant="outline" className="rounded-full" asChild>
            <a href={url} target="_blank" rel="noreferrer">
              <ExternalLink />
              View pull request
            </a>
          </Button>
        ) : (
          <MergeButton
            reason={reason}
            retry={retry}
            base={base}
            disabled={disabled}
            merging={merging}
            how={how}
            pr={pr}
            onMerge={onMerge}
          />
        )}
        <Button
          size="sm"
          variant="outline"
          className="rounded-full aria-expanded:border-foreground/15 aria-expanded:bg-accent aria-expanded:shadow-none"
          disabled={agentDisabled}
          title={agentDisabled ? "Agent needs a work report" : undefined}
          aria-expanded={chat}
          onClick={onAgent}
        >
          <MousePointer2 className={chat ? "fill-current" : undefined} />
          Agent
        </Button>
      </div>
    </PageToolbar>
  );
}

export type DeliverHow = "merge" | "pr";

// MergeButton asks Redpact to land the work: merge it into base here, or
// push the branch and open a pull request on origin. The settings pick
// which one the button does; the menu beside it offers the other.
export function MergeButton({
  reason,
  retry = false,
  base,
  disabled,
  merging,
  how = "merge",
  pr,
  onMerge,
}: {
  base?: string | null;
  disabled: boolean;
  merging: boolean;
  reason?: string;
  retry?: boolean;
  how?: DeliverHow;
  pr?: PROption;
  onMerge: (how: DeliverHow) => void;
}) {
  const name = how === "pr" ? "pull request" : "merge";
  const idle = how === "pr" ? "Open pull request" : "Merge";
  const hint = how === "pr" ? pr?.remote && "Push to " + pr.remote : base ? "Merge into " + base : "Merge";
  const button = (
    <Button
      size="sm"
      className={pr ? "rounded-l-full rounded-r-none pr-2" : "rounded-full"}
      aria-description={reason || undefined}
      title={hint && !reason ? hint + " (" + shortcutLabel("mod+Enter") + ")" : undefined}
      disabled={disabled || merging}
      onClick={() => onMerge(how)}
    >
      {merging ? (how === "pr" ? "Opening…" : "Merging…") : retry ? "Retry " + name : idle}
    </Button>
  );
  const group = !pr ? (
    button
  ) : (
    <div className="inline-flex items-center gap-px">
      {button}
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button size="sm" className="rounded-l-none rounded-r-full px-1.5" aria-label="Merge options" disabled={disabled || merging}>
            <ChevronDown />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-72">
          <DropdownMenuItem onSelect={() => onMerge("merge")}>
            <GitMerge />
            <span className="flex min-w-0 flex-col">
              <span>Merge</span>
              <span className="truncate text-xs text-muted-foreground">
                {base ? "Into " + base + " on this machine" : "On this machine"}
              </span>
            </span>
          </DropdownMenuItem>
          <DropdownMenuItem disabled={!pr.available} onSelect={() => onMerge("pr")}>
            <GitPullRequest />
            <span className="flex min-w-0 flex-col">
              <span>Open pull request</span>
              <span className="truncate text-xs text-muted-foreground">{pr.available ? "Push to " + pr.remote : pr.reason}</span>
            </span>
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  );
  if (!reason) {
    return group;
  }
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span tabIndex={0} aria-label={reason} className="inline-flex rounded-full focus-visible:outline-2 focus-visible:outline-ring">
          {group}
        </span>
      </TooltipTrigger>
      <TooltipContent side="top" sideOffset={6} className="pointer-events-none">
        {reason}
      </TooltipContent>
    </Tooltip>
  );
}
