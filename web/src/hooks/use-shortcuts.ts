import { useEffect, useEffectEvent } from "react";

const typing = "input, textarea, select, [contenteditable]";
const overlay = '[role="dialog"], [role="menu"], [role="listbox"]';

// A Korean or other non-Latin input source reports its own letter in key, so
// the physical key stands in for it.
function letter(event: KeyboardEvent) {
  return /^[a-z]$/i.test(event.key) ? event.key.toLowerCase() : event.code.replace(/^Key/, "").toLowerCase();
}

// useShortcuts runs an action on a single letter, unless the person is typing
// or has a dialog or menu open.
export function useShortcuts(actions: Record<string, () => void>) {
  const press = useEffectEvent((event: KeyboardEvent) => {
    if (event.defaultPrevented || event.isComposing || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) {
      return;
    }
    if ((event.target instanceof Element && event.target.closest(typing)) || document.querySelector(overlay)) {
      return;
    }
    const key = letter(event);
    if (Object.hasOwn(actions, key)) {
      event.preventDefault();
      actions[key]();
    }
  });
  useEffect(() => {
    window.addEventListener("keydown", press);
    return () => window.removeEventListener("keydown", press);
  }, []);
}
