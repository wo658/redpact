import { describe, expect, it } from "vitest";
import { followSystemTheme, followTheme, parseTheme } from "./theme";

// A stand-in for matchMedia("(prefers-color-scheme: dark)").
function scheme(dark: boolean) {
  const listeners = new Set<() => void>();
  const media = {
    matches: dark,
    addEventListener: (_: string, l: () => void) => listeners.add(l),
    removeEventListener: (_: string, l: () => void) => listeners.delete(l),
  };
  return {
    media,
    set(d: boolean) {
      media.matches = d;
      listeners.forEach((l) => l());
    },
    listening: () => listeners.size,
  };
}

describe("followSystemTheme", () => {
  it("puts the system's light or dark on the root, and follows it", () => {
    const root = document.createElement("html");
    const s = scheme(true);
    const stop = followSystemTheme(root, s.media);
    expect(root.dataset.theme).toBe("dark");
    s.set(false);
    expect(root.dataset.theme).toBe("light");
    stop();
    expect(s.listening()).toBe(0);
  });

  it("stays light without a media query", () => {
    const root = document.createElement("html");
    followSystemTheme(root, undefined);
    expect(root.dataset.theme).toBe("light");
  });
});

describe("followTheme", () => {
  it.each([
    ["light stays light on a dark system", "light", true, "light", 0],
    ["dark stays dark on a light system", "dark", false, "dark", 0],
    ["system follows the system", "system", true, "dark", 1],
  ] as const)("%s", (_, choice, dark, want, listening) => {
    const root = document.createElement("html");
    const s = scheme(dark);
    const stop = followTheme(choice, root, s.media);
    expect(root.dataset.theme).toBe(want);
    expect(s.listening()).toBe(listening);
    stop();
    expect(s.listening()).toBe(0);
  });
});

describe("parseTheme", () => {
  it.each([
    ["light", "light"],
    ["dark", "dark"],
    ["system", "system"],
    [null, "system"],
    ["sepia", "system"],
  ])("%s", (raw, want) => {
    expect(parseTheme(raw)).toBe(want);
  });
});
