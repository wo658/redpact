import { useEffect, useEffectEvent, useState } from "react";

// A shortcut is a modifier and a key, "mod+1" or "alt+1". mod is Command on a
// Mac and Control elsewhere.
type Modifier = "mod" | "alt";

const typing = "input, textarea, select, [contenteditable]";
const overlay = '[role="dialog"], [role="menu"], [role="listbox"]';
const holdMs = 300;

function isMac() {
  return /Mac|iPhone|iPad/.test(navigator.platform);
}

// The modifier an event holds, when it holds exactly one. AltGr reports
// Control and Alt together, so it types its character as usual.
function modifierOf(event: KeyboardEvent): Modifier | undefined {
  const held = [event.metaKey, event.ctrlKey, event.altKey, event.shiftKey].filter(Boolean).length;
  if (held !== 1) {
    return undefined;
  }
  if (event.altKey) {
    return "alt";
  }
  return (isMac() ? event.metaKey : event.ctrlKey) ? "mod" : undefined;
}

export function shortcutLabel(shortcut: string) {
  const [modifier, key] = shortcut.split("+");
  if (isMac()) {
    return (modifier === "mod" ? "⌘" : "⌥") + (key === "Enter" ? "⏎" : key);
  }
  return (modifier === "mod" ? "Ctrl" : "Alt") + "+" + key;
}

// useShortcuts runs the action of a shortcut, unless a dialog or menu is open.
// While the person types, only mod with a number still works: the others mean
// something to the text field.
export function useShortcuts(actions: Record<string, () => void>) {
  const press = useEffectEvent((event: KeyboardEvent) => {
    const modifier = modifierOf(event);
    if (!modifier || event.defaultPrevented || event.isComposing || document.querySelector(overlay)) {
      return;
    }
    // code, not key: Option+1 types ¡ on a Mac.
    const key = event.code.replace(/^Digit/, "");
    const shortcut = modifier + "+" + key;
    if (!Object.hasOwn(actions, shortcut)) {
      return;
    }
    if (event.target instanceof Element && event.target.closest(typing) && (modifier === "alt" || key === "Enter")) {
      return;
    }
    event.preventDefault();
    actions[shortcut]();
  });
  useEffect(() => {
    window.addEventListener("keydown", press);
    return () => window.removeEventListener("keydown", press);
  }, []);
}

// useHeld says whether the modifier alone has been held long enough to ask for
// the numbers, so that they do not flash on every copy or paste.
export function useHeld(modifier: Modifier) {
  const [held, setHeld] = useState(false);
  useEffect(() => {
    let timer: number | undefined;
    function clear() {
      window.clearTimeout(timer);
      timer = undefined;
      setHeld(false);
    }
    function down(event: KeyboardEvent) {
      if (event.code.startsWith("Digit")) {
        return;
      }
      if (!/^(Meta|Control|Alt)$/.test(event.key) || modifierOf(event) !== modifier || document.querySelector(overlay)) {
        clear();
        return;
      }
      timer ??= window.setTimeout(() => setHeld(true), holdMs);
    }
    function up(event: KeyboardEvent) {
      if (!event.code.startsWith("Digit")) {
        clear();
      }
    }
    window.addEventListener("keydown", down);
    window.addEventListener("keyup", up);
    window.addEventListener("blur", clear);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("keydown", down);
      window.removeEventListener("keyup", up);
      window.removeEventListener("blur", clear);
    };
  }, [modifier]);
  return held;
}
