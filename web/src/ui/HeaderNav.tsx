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
  work: { id: string; branch: string; href: string; state: { label: string; tone: StateTone }; note?: string; current: boolean }[];
};

export const HeaderNavContext = createContext<HeaderNav | null>(null);

const here = (on: boolean) => (on ? ({ "aria-current": "page" } as const) : {});

// WorkMenuItems are the worktrees in a branch chip's menu, in the
// sidebar's order, each with its state dot. The sidebar's group titles are
// left out: the menu is for moving on, and the dots say which need you.
export function WorkMenuItems({ work }: { work: HeaderNav["work"] }): ReactNode {
  return work.map((r) => (
    <Menu.Link key={r.id} href={r.href} {...here(r.current)}>
      <span className="row head-menu-row" title={r.branch}>
        <StateDot label={r.state.label} tone={r.state.tone} />
        <span className="ell head-menu-label mono">{r.branch}</span>
        {r.note && <span className="t-meta">{r.note}</span>}
        {r.current ? <Check className="icon icon-sm" aria-hidden="true" /> : <span className="icon icon-sm" />}
      </span>
    </Menu.Link>
  ));
}
