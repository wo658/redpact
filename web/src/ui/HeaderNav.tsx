import { Menu } from "@openai/apps-sdk-ui/components/Menu";
import { Check } from "lucide-react";
import { createContext, type ReactNode } from "react";
import type { StateTone } from "../model/inbox";
import { StateDot } from "./StateBadge";

// HeaderNav is what a work's branch chip moves between: the worktrees as
// the sidebar groups them. The shell builds it from the sidebar's own lists,
// so the two never disagree; the chip only lets you move on with the
// sidebar folded. A page's name stays a plain word.
export type HeaderNav = {
  work: {
    title: string;
    rows: { id: string; branch: string; href: string; state: { label: string; tone: StateTone }; note?: string; current: boolean }[];
  }[];
};

export const HeaderNavContext = createContext<HeaderNav | null>(null);

const here = (on: boolean) => (on ? ({ "aria-current": "page" } as const) : {});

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
