import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Menu } from "@openai/apps-sdk-ui/components/Menu";
import { ChevronDown } from "lucide-react";
import { useContext, type ReactNode } from "react";
import { copyText } from "./clipboard";
import { HeaderNavContext, WorkMenuItems } from "./HeaderNav";
import { SidebarToggleSlot } from "./sidebarToggle";

// WorkHeader is a piece of work's toolbar, one row as Xcode's: the branch as
// the window's title, alone (the sidebar row already shows its state, and
// the Tests tab says why); the `views` (Report, Tests, Diff) in the middle;
// on the right the shown tab's `tools`, then the `actions`: the decision and
// Ask at the end. There is no More menu: the branch opens its own menu to
// copy its name or the worktree path, running the tests again is a Tests
// tool, and asking the agent for changes starts in the Ask panel. Under the
// shell the same menu also lists the other worktrees, as the sidebar does,
// and the chip carries the branch's state dot, so the sidebar can stay
// folded.
export function WorkHeader({
  branch,
  path,
  views,
  tools,
  actions,
  onCopied,
}: {
  branch: string;
  // The worktree's folder.
  path: string;
  views?: ReactNode;
  tools?: ReactNode;
  actions?: ReactNode;
  // Told what was copied, for a toast; a failed copy tells nothing.
  onCopied?: (text: string) => void;
}) {
  const copy = (text: string) => () => {
    copyText(text).then(
      () => onCopied?.(text),
      () => {},
    );
  };
  const work = useContext(HeaderNavContext)?.work ?? [];
  const state = work.flatMap((g) => g.rows).find((r) => r.current)?.state;
  return (
    <header className="ph">
      <div className="ph-text">
        <SidebarToggleSlot />
        <h1 className="t-title">
          <Menu>
            <Menu.Trigger>
              <button
                type="button"
                className="head-chip branch-menu"
                aria-label={branch}
                title="Switch worktree, or copy its branch or path"
              >
                {/* The dot is seen, not read: the heading names the branch alone,
                    and the sidebar row and the Tests tab say the state. */}
                {state && <span className={`state-dot tone-${state.tone}`} aria-hidden="true" title={state.label} />}
                <span className="ell">{branch}</span>
                <ChevronDown className="icon icon-sm" aria-hidden="true" />
              </button>
            </Menu.Trigger>
            <Menu.Content align="start" minWidth={work.length ? 280 : 220}>
              {work.length > 0 && (
                <>
                  <WorkMenuItems work={work} />
                  <Menu.Separator />
                </>
              )}
              <Menu.Item onSelect={copy(branch)}>Copy branch name</Menu.Item>
              <Menu.Item onSelect={copy(path)}>Copy worktree path</Menu.Item>
            </Menu.Content>
          </Menu>
        </h1>
      </div>
      <div className="ph-views">{views}</div>
      <div className="ph-actions">
        {tools}
        {actions}
      </div>
    </header>
  );
}

// ToolbarButton is an icon tool in a toolbar: ghost, round, named for
// screen readers since it shows no word.
export function ToolbarButton({
  label,
  children,
  ...rest
}: { label: string; children: ReactNode } & Pick<Parameters<typeof Button>[0], "disabled" | "onClick" | "title" | "aria-pressed">) {
  return (
    <Button color="secondary" variant="ghost" size="sm" pill uniform aria-label={label} title={label} {...rest}>
      {children}
    </Button>
  );
}
