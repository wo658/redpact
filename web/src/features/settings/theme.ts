import { useState } from "react";

type SchemeQuery = Pick<MediaQueryList, "matches"> & {
  addEventListener(type: "change", listener: () => void): void;
  removeEventListener(type: "change", listener: () => void): void;
};

// A person picks light or dark, or follows the system.
export const THEMES = ["system", "light", "dark"] as const;
export type ThemeChoice = (typeof THEMES)[number];

const systemQuery = () => window.matchMedia?.("(prefers-color-scheme: dark)");

// followSystemTheme puts data-theme="light" or "dark" on the root, as the
// system prefers, and keeps it in step. The design system's colors follow
// data-theme. Answers a function that stops following.
export function followSystemTheme(
  root: HTMLElement = document.documentElement,
  query: SchemeQuery | undefined = systemQuery(),
): () => void {
  const apply = () => {
    root.dataset.theme = query?.matches ? "dark" : "light";
  };
  apply();
  query?.addEventListener("change", apply);
  return () => query?.removeEventListener("change", apply);
}

// followTheme applies a choice: a fixed theme, or the system's.
export function followTheme(
  choice: ThemeChoice,
  root: HTMLElement = document.documentElement,
  query: SchemeQuery | undefined = systemQuery(),
): () => void {
  if (choice === "system") {
    return followSystemTheme(root, query);
  }
  root.dataset.theme = choice;
  return () => {};
}

export function parseTheme(raw: string | null): ThemeChoice {
  return THEMES.find((t) => t === raw) ?? "system";
}

// The choice is kept in this browser, like the text size: the runtime has
// no route for app settings yet.
const KEY = "redpact.theme";

export function storedTheme(): ThemeChoice {
  try {
    return parseTheme(window.localStorage.getItem(KEY));
  } catch {
    return "system";
  }
}

let stopFollowing = () => {};

// applyTheme replaces whatever theme the app followed before.
export function applyTheme(choice: ThemeChoice) {
  stopFollowing();
  stopFollowing = followTheme(choice);
}

export function useTheme(): [ThemeChoice, (t: ThemeChoice) => void] {
  const [theme, setTheme] = useState(storedTheme);
  const set = (t: ThemeChoice) => {
    setTheme(t);
    applyTheme(t);
    try {
      window.localStorage.setItem(KEY, t);
    } catch {
      // Not kept across reloads; the theme still applies now.
    }
  };
  return [theme, set];
}
