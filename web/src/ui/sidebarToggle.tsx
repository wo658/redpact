import { createContext, useContext, type ReactNode } from "react";

// The shell hands every toolbar the sidebar's open button while the sidebar
// is hidden or the window is narrow, so it sits at the toolbar's left end,
// as Finder's does, rather than floating over the page.
export const SidebarToggleContext = createContext<ReactNode>(null);

export function SidebarToggleSlot() {
  return <>{useContext(SidebarToggleContext)}</>;
}
