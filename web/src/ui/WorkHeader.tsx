import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Menu } from "@openai/apps-sdk-ui/components/Menu";
import { ChevronDown } from "lucide-react";
import type { ReactNode } from "react";
import { copyText } from "./clipboard";
import { SidebarToggleSlot } from "./sidebarToggle";

// WorkHeader is a piece of work's toolbar, one row as Xcode's: the branch as
// the window's title, alone (the sidebar row already shows its state, and
// the Tests tab says why); the `views` (Report, Tests, Diff) in the middle;
// on the right the shown tab's `tools`, then the `actions`: the decision and
// Ask at the end. There is no More menu: the branch opens its own menu to
// copy its name or the worktree path, running the tests again is a Tests
// tool, and asking the agent for changes starts in the Ask panel.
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
  return (
    <header className="ph">
      <div className="ph-text">
        <SidebarToggleSlot />
        <h1 className="t-title">
          <Menu>
            <Menu.Trigger>
              <button type="button" className="branch-menu" title="Copy branch name or worktree path">
                <span className="ell">{branch}</span>
                <ChevronDown className="icon icon-sm" aria-hidden="true" />
              </button>
            </Menu.Trigger>
            <Menu.Content align="start" minWidth={220}>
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
