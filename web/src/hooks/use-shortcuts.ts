import { useEffect, useEffectEvent, useState } from "react";

// A shortcut is a single key, "j" or "?", or a modifier and a key, "alt+1".
// mod is Command on a Mac and Control elsewhere. Command or Control with a
// number is not used: browsers switch tabs with it.
type Modifier = "mod" | "alt";

const typing = "input, textarea, select, [contenteditable]";
const overlay = '[role="dialog"], [role="menu"], [role="listbox"]';
const holdMs = 300;
const singleKeysKey = "redpact.singleKeys";

// Speech input can set off single keys by accident, so people can turn them
// off (WCAG 2.1.4). Each key press reads the choice, so it applies at once.
export function singleKeysOn() {
  try {
    return localStorage.getItem(singleKeysKey) !== "off";
  } catch {
    return true;
  }
}

export function setSingleKeys(on: boolean) {
  try {
    if (on) {
      localStorage.removeItem(singleKeysKey);
    } else {
      localStorage.setItem(singleKeysKey, "off");
    }
  } catch {
    // Without storage the keys stay on.
  }
}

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

// The single key an event types. A Korean or other non-Latin input source
// reports its own letter in key, so the physical key stands in for it.
function singleKeyOf(event: KeyboardEvent) {
  if (event.metaKey || event.ctrlKey || event.altKey) {
    return undefined;
  }
  if (event.key === "?") {
    return "?";
  }
  if (event.shiftKey) {
    return undefined;
  }
  return /^[a-z]$/i.test(event.key) ? event.key.toLowerCase() : event.code.replace(/^Key/, "").toLowerCase();
}

function shortcutOf(event: KeyboardEvent) {
  const modifier = modifierOf(event);
  if (modifier) {
    // code, not key: Option+1 types ¡ on a Mac.
    return modifier + "+" + event.code.replace(/^Digit/, "");
  }
  return singleKeysOn() ? singleKeyOf(event) : undefined;
}

export function shortcutLabel(shortcut: string) {
  const [modifier, key] = shortcut.split("+");
  if (isMac()) {
    return (modifier === "mod" ? "⌘" : "⌥") + (key === "Enter" ? "⏎" : key);
  }
  return (modifier === "mod" ? "Ctrl" : "Alt") + "+" + key;
}

// useShortcuts runs the action of a shortcut, unless the person is typing or
// has a dialog or menu open.
export function useShortcuts(actions: Record<string, () => void>) {
  const press = useEffectEvent((event: KeyboardEvent) => {
    if (event.defaultPrevented || event.isComposing) {
      return;
    }
    if ((event.target instanceof Element && event.target.closest(typing)) || document.querySelector(overlay)) {
      return;
    }
    const shortcut = shortcutOf(event);
    if (!shortcut || !Object.hasOwn(actions, shortcut)) {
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
