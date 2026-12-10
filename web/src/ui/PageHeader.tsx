import type { ReactNode } from "react";
import { SidebarToggleSlot } from "./sidebarToggle";

// PageHeader is the toolbar of a page that is not one piece of work, one
// row as Xcode's: the page's name on the left, its view switch (`views`:
// tabs, or the repositories it switches between) in the middle, and its
// tools on the right. The middle is always there, so the tools never move
// when a page has no views.
export function PageHeader({ title, views, children }: { title: string; views?: ReactNode; children?: ReactNode }) {
  return (
    <header className="ph">
      <div className="ph-text">
        <SidebarToggleSlot />
        {title && <h1 className="t-title">{title}</h1>}
      </div>
      <div className="ph-views">{views}</div>
      <div className="ph-actions">{children}</div>
    </header>
  );
}
