import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { composeStories } from "@storybook/react-vite";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import * as stories from "./pages/worktree.stories";
import { findEnabledButton } from "./enabled-button";

const { Overview: Dashboard } = composeStories(stories);
beforeEach(() => {
  vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
  Element.prototype.scrollIntoView = vi.fn();
  localStorage.clear();
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const codes: Record<string, string> = { Enter: "Enter", "¡": "Digit1", "?": "Slash", ㅓ: "KeyJ" };
function press(key: string, init: KeyboardEventInit = {}, target: Element = document.body) {
  const code = codes[key] ?? (/^\d$/.test(key) ? "Digit" + key : "Key" + key.toUpperCase());
  return fireEvent.keyDown(target, { key, code, ...init });
}
function onMac() {
  vi.spyOn(window.navigator, "platform", "get").mockReturnValue("MacIntel");
}
function selectedTab() {
  return document.querySelector('[aria-keyshortcuts][aria-selected="true"]')?.getAttribute("aria-keyshortcuts");
}
function rows() {
  return [...screen.getByRole("region", { name: "Worktree list" }).querySelectorAll("button[data-checkout]")];
}
function current() {
  return rows().findIndex((row) => row.hasAttribute("aria-current"));
}
async function open(props: Partial<React.ComponentProps<typeof Dashboard>> = {}) {
  render(<Dashboard {...props} />);
  await screen.findByRole("button", { name: "feat/vacancy-alerts" });
  await screen.findByRole("tab", { name: "Overview" });
}

it("steps through the worktrees with J and K", async () => {
  await open();
  expect(current()).toBe(0);
  press("k");
  expect(current()).toBe(0);
  press("j");
  expect(current()).toBe(1);
  // A Korean input source reports its own letter for the J key.
  press("ㅓ");
  expect(current()).toBe(2);
  press("k");
  expect(current()).toBe(1);
  for (const _ of rows()) {
    press("j");
  }
  expect(current()).toBe(rows().length - 1);
});

it("skips the worktrees of a folded group", async () => {
  await open();
  const third = rows()[2].getAttribute("title");
  fireEvent.click(screen.getByRole("button", { name: /^Blocked/ }));
  press("j");
  expect(rows()[current()].getAttribute("title")).toBe(third);
});

it.each([
  ["Control", { ctrlKey: true }, () => {}],
  ["Command on a Mac", { metaKey: true }, onMac],
])("leaves %s with a number or a letter to the browser", async (_, modifier, platform) => {
  platform();
  await open();
  expect(press("2", modifier)).toBe(true);
  expect(press("j", modifier)).toBe(true);
  expect(current()).toBe(0);
});

it("lists the shortcuts with ? and from the sidebar", async () => {
  await open();
  press("?", { shiftKey: true });
  expect(screen.getByRole("dialog", { name: "Keyboard shortcuts" }).textContent).toContain("Next or previous worktree");
  press("j", {}, screen.getByRole("dialog"));
  fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(current()).toBe(0);
  fireEvent.click(screen.getByRole("button", { name: "Keyboard shortcuts" }));
  expect(screen.getByRole("dialog", { name: "Keyboard shortcuts" })).toBeTruthy();
});

it("turns off the single keys and keeps the others", async () => {
  await open();
  fireEvent.click(screen.getByRole("button", { name: "Keyboard shortcuts" }));
  fireEvent.click(screen.getByRole("switch", { name: "Single-key shortcuts" }));
  fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  press("j");
  press("?", { shiftKey: true });
  expect(current()).toBe(0);
  expect(screen.queryByRole("dialog")).toBeNull();
  press("2", { altKey: true });
  expect(selectedTab()).toBe("Alt+2");
  cleanup();
  await open();
  press("j");
  expect(current()).toBe(0);
});

it("opens the review tabs with Alt and a number", async () => {
  await open();
  press("2", { altKey: true });
  expect(selectedTab()).toBe("Alt+2");
  press("3", { altKey: true });
  expect(selectedTab()).toBe("Alt+3");
  // Option+1 types ¡ on a Mac.
  press("¡", { altKey: true });
  expect(selectedTab()).toBe("Alt+1");
});

it("focuses Merge and leaves the request to the person", async () => {
  const write = vi.fn(async () => ({}));
  await open({ write });
  await findEnabledButton("Merge");
  expect(press("Enter", { ctrlKey: true })).toBe(false);
  expect(document.activeElement).toBe(screen.getByRole("button", { name: "Merge" }));
  expect(press("Enter", { ctrlKey: true }, document.activeElement!)).toBe(false);
  expect(write).not.toHaveBeenCalled();
});

it("shows why a blocked worktree cannot merge", async () => {
  const read = Dashboard.args.read!;
  await open({
    read: async (path, signal) => {
      const value = await read(path, signal);
      return path === "reports/vacancy" ? { ...(value as object), state: "draft" } : value;
    },
  });
  await screen.findByLabelText("Waiting for an updated report.");
  press("Enter", { ctrlKey: true });
  expect(document.activeElement?.getAttribute("aria-label")).toBe("Waiting for an updated report.");
});

it("leaves every key to the text while typing", async () => {
  await open();
  fireEvent.click(screen.getByRole("button", { name: "Agent" }));
  const message = screen.getByRole("textbox", { name: "Message" });
  press("2", { altKey: true }, message);
  expect(selectedTab()).toBe("Alt+1");
  message.focus();
  press("Enter", { ctrlKey: true }, message);
  expect(document.activeElement).toBe(message);
  press("j", {}, message);
  press("?", { shiftKey: true }, message);
  expect(current()).toBe(0);
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("does nothing behind an open dialog", async () => {
  await open();
  fireEvent.click(screen.getByRole("button", { name: "Settings" }));
  press("2", { altKey: true }, screen.getByRole("dialog"));
  expect(selectedTab()).toBe("Alt+1");
});

it("shows the tab numbers while Alt is held", async () => {
  await open();
  const hints = () => [...document.querySelectorAll("kbd")].map((hint) => hint.textContent);
  expect(hints()).toEqual([]);
  fireEvent.keyDown(document.body, { key: "Alt", code: "AltLeft", altKey: true });
  await waitFor(() => expect(hints()).toEqual(["Alt+1", "Alt+2", "Alt+3"]));
  fireEvent.blur(window);
  expect(hints()).toEqual([]);
});

it("does not flash the numbers for other shortcuts", async () => {
  await open();
  vi.useFakeTimers();
  try {
    fireEvent.keyDown(document.body, { key: "Alt", code: "AltLeft", altKey: true });
    fireEvent.keyDown(document.body, { key: "c", code: "KeyC", altKey: true });
    act(() => vi.advanceTimersByTime(2000));
    expect(document.querySelector("kbd")).toBeNull();
  } finally {
    vi.useRealTimers();
  }
});
