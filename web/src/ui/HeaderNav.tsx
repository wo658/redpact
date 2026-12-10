import { Menu } from "@openai/apps-sdk-ui/components/Menu";
import { Check, ChevronDown, type LucideIcon } from "lucide-react";
import { createContext, type ReactNode } from "react";
import type { StateTone } from "../model/inbox";
import { StateDot } from "./StateBadge";

// HeaderNav is what a toolbar's left chip moves between: the shell's pages,
// and the worktrees as the sidebar groups them. The shell builds it from the
// sidebar's own lists, so the two never disagree; the chip only lets you
// move on with the sidebar folded. Without it a toolbar shows a plain name.
export type HeaderNav = {
  pages: { label: string; icon: LucideIcon; href: string; current: boolean; word?: string }[];
  work: {
    title: string;
    rows: { id: string; branch: string; href: string; state: { label: string; tone: StateTone }; note?: string; current: boolean }[];
  }[];
};

export const HeaderNavContext = createContext<HeaderNav | null>(null);

const here = (on: boolean) => (on ? ({ "aria-current": "page" } as const) : {});

// PageMenu is a page's chip: its icon and name, opening the pages beside it.
export function PageMenu({ pages }: { pages: HeaderNav["pages"] }) {
  const current = pages.find((p) => p.current);
  if (!current) {
    return null;
  }
  return (
    <Menu>
      <Menu.Trigger>
        <button type="button" className="head-chip" aria-label={current.label} title="Go to another page">
          <current.icon className="icon icon-sm head-chip-lead" aria-hidden="true" />
          <span className="ell">{current.label}</span>
          <ChevronDown className="icon icon-sm" aria-hidden="true" />
        </button>
      </Menu.Trigger>
      <Menu.Content align="start" minWidth={220}>
        {pages.map((p) => (
          <Menu.Link key={p.label} href={p.href} {...here(p.current)}>
            <span className="row head-menu-row">
              <p.icon className="icon icon-sm" aria-hidden="true" />
              <span className="ell head-menu-label">{p.label}</span>
              {p.word && <span className="t-meta">{p.word}</span>}
              {p.current ? <Check className="icon icon-sm" aria-hidden="true" /> : <span className="icon icon-sm" />}
            </span>
          </Menu.Link>
        ))}
      </Menu.Content>
    </Menu>
  );
}

// WorkMenuItems are the worktrees in a branch chip's menu, under the
// sidebar's group titles, each with its state dot.
export function WorkMenuItems({ work }: { work: HeaderNav["work"] }): ReactNode {
  return work.map((g) => (
    <div key={g.title} role="group" aria-label={g.title}>
      <div className="head-menu-group t-label" aria-hidden="true">
        {g.title}
      </div>
      {g.rows.map((r) => (
        <Menu.Link key={r.id} href={r.href} {...here(r.current)}>
          <span className="row head-menu-row" title={r.branch}>
            <StateDot label={r.state.label} tone={r.state.tone} />
            <span className="ell head-menu-label mono">{r.branch}</span>
            {r.note && <span className="t-meta">{r.note}</span>}
            {r.current ? <Check className="icon icon-sm" aria-hidden="true" /> : <span className="icon icon-sm" />}
          </span>
        </Menu.Link>
      ))}
    </div>
  ));
}
