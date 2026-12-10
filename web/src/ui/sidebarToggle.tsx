import { createContext, useContext, type ReactNode } from "react";

// In a narrow window the shell hands every toolbar the drawer's button, so
// it sits at the toolbar's left end, as Finder's does. A wide window's
// button floats instead, to glide between the sidebar and the toolbar.
export const SidebarToggleContext = createContext<ReactNode>(null);

export function SidebarToggleSlot() {
  return <>{useContext(SidebarToggleContext)}</>;
}
