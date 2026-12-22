import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { composeStories } from "@storybook/react-vite";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import * as stories from "./pages/worktree.stories";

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
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const codes: Record<string, string> = { Enter: "Enter", "¡": "Digit1" };
function press(key: string, init: KeyboardEventInit = {}, target: Element = document.body) {
  return fireEvent.keyDown(target, { key, code: codes[key] ?? "Digit" + key, ...init });
}
function onMac() {
  vi.spyOn(window.navigator, "platform", "get").mockReturnValue("MacIntel");
}
function selectedTab() {
  return document.querySelector('[aria-keyshortcuts][aria-selected="true"]')?.getAttribute("aria-keyshortcuts");
}
function rows() {
  return [...screen.getByRole("region", { name: "Worktree list" }).querySelectorAll("button[title]")];
}
function current() {
  return rows().findIndex((row) => row.hasAttribute("aria-current"));
}
async function open(props: Partial<React.ComponentProps<typeof Dashboard>> = {}) {
  render(<Dashboard {...props} />);
  await screen.findByRole("button", { name: "feat/vacancy-alerts" });
  await screen.findByRole("tab", { name: "Overview" });
}

it.each([
  ["Control", { ctrlKey: true }, { metaKey: true }, () => {}],
  ["Command on a Mac", { metaKey: true }, { ctrlKey: true }, onMac],
])("opens the numbered worktree with %s", async (_, modifier, other, platform) => {
  platform();
  await open();
  expect(current()).toBe(0);
  press("2", other);
  press("2");
  expect(current()).toBe(0);
  expect(press("2", modifier)).toBe(false);
  expect(current()).toBe(1);
  press("1", modifier);
  expect(current()).toBe(0);
});

it("numbers only the worktrees on screen", async () => {
  await open();
  const third = rows()[2].getAttribute("title");
  fireEvent.click(screen.getByRole("button", { name: /^Blocked/ }));
  press("2", { ctrlKey: true });
  expect(rows()[current()].getAttribute("title")).toBe(third);
});

it("leaves a number without a worktree to the browser", async () => {
  await open();
  expect(rows().length).toBeLessThan(9);
  expect(press("9", { ctrlKey: true })).toBe(true);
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
  await screen.findByText(/Work report · v2/);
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

it("switches worktrees while typing but leaves Alt and Enter to the text", async () => {
  await open();
  fireEvent.click(screen.getByRole("button", { name: "Agent" }));
  const message = screen.getByRole("textbox", { name: "Message" });
  press("2", { altKey: true }, message);
  expect(selectedTab()).toBe("Alt+1");
  message.focus();
  press("Enter", { ctrlKey: true }, message);
  expect(document.activeElement).toBe(message);
  press("2", { ctrlKey: true }, message);
  expect(current()).toBe(1);
});

it("does nothing behind an open dialog", async () => {
  await open();
  fireEvent.click(screen.getByRole("button", { name: "Settings" }));
  press("2", { altKey: true }, screen.getByRole("dialog"));
  expect(selectedTab()).toBe("Alt+1");
});

it("shows the numbers while the modifier is held", async () => {
  await open();
  const hints = () => [...document.querySelectorAll("kbd")].map((hint) => hint.textContent);
  expect(hints()).toEqual([]);
  fireEvent.keyDown(document.body, { key: "Control", code: "ControlLeft", ctrlKey: true });
  await waitFor(() => expect(hints().slice(0, 2)).toEqual(["Ctrl+1", "Ctrl+2"]));
  fireEvent.keyUp(document.body, { key: "Control", code: "ControlLeft" });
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
    fireEvent.keyDown(document.body, { key: "Control", code: "ControlLeft", ctrlKey: true });
    fireEvent.keyDown(document.body, { key: "c", code: "KeyC", ctrlKey: true });
    act(() => vi.advanceTimersByTime(2000));
    expect(document.querySelector("kbd")).toBeNull();
  } finally {
    vi.useRealTimers();
  }
});
