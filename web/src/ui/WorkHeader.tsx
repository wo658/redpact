import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Menu } from "@openai/apps-sdk-ui/components/Menu";
import { LoadingIndicator } from "@openai/apps-sdk-ui/components/Indicator";
import { ChevronRight, Ellipsis, GitPullRequestArrow } from "lucide-react";
import { Fragment, useId, type ReactNode } from "react";
import type { StateTone } from "../model/inbox";
import { copyText } from "./clipboard";

export interface MenuAction {
  label: string;
  onSelect: () => void;
}

// WorkHeader heads a piece of work in two rows. The first says where it is:
// the breadcrumb, the branch as the h1, its state, and the More actions menu,
// which holds the screen's other actions, then copying the branch name and
// the worktree path. The second says how it is seen and what to decide: the
// screen's `views` (its tabs and their tools), then its `actions` at the end.
export function WorkHeader({
  branch,
  path,
  state,
  crumb = [],
  sub,
  subId,
  views,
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
  views?: ReactNode;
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
  const more = (
    <Menu>
      <Menu.Trigger>
        <Button color="secondary" variant="ghost" size="xs" uniform aria-label="More actions">
          <Ellipsis className="icon" aria-hidden="true" />
        </Button>
      </Menu.Trigger>
      <Menu.Content align="start" minWidth={220}>
        {menu.map((m) => (
          <Menu.Item key={m.label} onSelect={m.onSelect}>
            {m.label}
          </Menu.Item>
        ))}
        <Menu.Item onSelect={copy(branch)}>Copy branch name</Menu.Item>
        <Menu.Item onSelect={copy(path)}>Copy worktree path</Menu.Item>
      </Menu.Content>
    </Menu>
  );
  return (
    <>
      <div className="ph">
        <div className="ph-text">
          {crumb.length > 0 && (
            <nav className="crumb" aria-label="Breadcrumb">
              {crumb.map((c) => (
                <Fragment key={c.label}>
                  {c.href ? <a href={c.href}>{c.label}</a> : <span>{c.label}</span>}
                  <ChevronRight className="icon icon-sm" aria-hidden="true" />
                </Fragment>
              ))}
            </nav>
          )}
          <div className="ph-title">
            {/* The state shows twice, as the icon's colour and as a quiet word, the way Linear marks a pull request. */}
            <GitPullRequestArrow className={state ? `icon tone-${state.tone}` : "icon"} aria-hidden="true" />
            <h1 className="t-title">{branch}</h1>
            {state && (
              <span className="ph-state">
                {state.tone === "run" && <LoadingIndicator aria-hidden="true" />}
                {state.label}
              </span>
            )}
            {more}
          </div>
          {sub && (
            <p className="t-meta" id={subId ?? ownId}>
              {sub}
            </p>
          )}
        </div>
      </div>
      <div className="work-views">
        {views}
        <div className="ph-actions">{actions}</div>
      </div>
    </>
  );
}
