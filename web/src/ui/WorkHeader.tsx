import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Menu } from "@openai/apps-sdk-ui/components/Menu";
import { ChevronRight, Ellipsis } from "lucide-react";
import { Fragment, useId, type ReactNode } from "react";
import type { StateTone } from "../model/inbox";
import { copyText } from "./clipboard";
import { StateBadge } from "./StateBadge";

export interface MenuAction {
  label: string;
  onSelect: () => void;
}

// WorkHeader heads a piece of work: a breadcrumb, the branch as the h1 beside
// its state, an optional line under it, and the actions. A screen passes one solid primary and one
// ghost secondary as `actions`; the More actions menu holds its other
// actions, then copying the branch name and the worktree path.
export function WorkHeader({
  branch,
  path,
  state,
  crumb = [],
  sub,
  subId,
  actions,
  menu = [],
  onCopied,
}: {
  branch: string;
  // The worktree's folder.
  path: string;
  state?: { label: string; tone: StateTone };
  // Links back up; the last part may have no link.
  crumb?: { label: string; href?: string }[];
  // A short line under the heading, such as how far the base moved; subId
  // lets an action point to it with aria-describedby.
  sub?: ReactNode;
  subId?: string;
  actions?: ReactNode;
  menu?: MenuAction[];
  // Told what was copied, for a toast; a failed copy tells nothing.
  onCopied?: (text: string) => void;
}) {
  const ownId = useId();
  const copy = (text: string) => () => {
    copyText(text).then(
      () => onCopied?.(text),
      () => {},
    );
  };
  return (
    <div className="ph">
      <div className="ph-text">
        {crumb.length > 0 && (
          <nav className="crumb" aria-label="Breadcrumb">
            {crumb.map((c, i) => (
              <Fragment key={c.label}>
                {i > 0 && <ChevronRight className="icon icon-sm" aria-hidden="true" />}
                {c.href ? <a href={c.href}>{c.label}</a> : <span>{c.label}</span>}
              </Fragment>
            ))}
          </nav>
        )}
        <div className="ph-title">
          <h1 className="t-title">{branch}</h1>
          {state && <StateBadge {...state} />}
        </div>
        {sub && (
          <p className="t-meta" id={subId ?? ownId}>
            {sub}
          </p>
        )}
      </div>
      <div className="ph-actions">
        {actions}
        <Menu>
          <Menu.Trigger>
            <Button color="secondary" variant="ghost" size="xs" uniform aria-label="More actions">
              <Ellipsis className="icon" aria-hidden="true" />
            </Button>
          </Menu.Trigger>
          <Menu.Content align="end" minWidth={220}>
            {menu.map((m) => (
              <Menu.Item key={m.label} onSelect={m.onSelect}>
                {m.label}
              </Menu.Item>
            ))}
            <Menu.Item onSelect={copy(branch)}>Copy branch name</Menu.Item>
            <Menu.Item onSelect={copy(path)}>Copy worktree path</Menu.Item>
          </Menu.Content>
        </Menu>
      </div>
    </div>
  );
}
