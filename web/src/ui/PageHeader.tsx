import { useContext, type ReactNode } from "react";
import { HeaderNavContext, PageMenu } from "./HeaderNav";
import { SidebarToggleSlot } from "./sidebarToggle";

// PageHeader is the toolbar of a page that is not one piece of work, one
// row as Xcode's: the page's name on the left, its view switch (`views`:
// tabs, or the repositories it switches between) in the middle, and its
// tools on the right. The middle is always there, so the tools never move
// when a page has no views. On a page the shell lists, the name is a chip
// that moves to the other pages, as a work's branch chip moves to the other
// worktrees; `trail` follows it, such as the repository being set up.
export function PageHeader({ title, trail, views, children }: { title: string; trail?: string; views?: ReactNode; children?: ReactNode }) {
  const nav = useContext(HeaderNavContext);
  const chip = nav?.pages.some((p) => p.current);
  return (
    <header className="ph">
      <div className="ph-text">
        <SidebarToggleSlot />
        {(title || trail) && (
          <h1 className="t-title">
            {chip && nav ? <PageMenu pages={nav.pages} /> : title}
            {trail && (
              <>
                <span className="ph-trail-sep"> / </span>
                <span className="ell">{trail}</span>
              </>
            )}
          </h1>
        )}
      </div>
      <div className="ph-views">{views}</div>
      <div className="ph-actions">{children}</div>
    </header>
  );
}
