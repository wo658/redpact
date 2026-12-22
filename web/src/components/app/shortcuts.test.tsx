import { cleanup, fireEvent, render, screen } from "@testing-library/react";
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
  Element.prototype.scrollIntoView = vi.fn();
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function press(key: string, init: KeyboardEventInit = {}, target: Element = document.body) {
  fireEvent.keyDown(target, { key, code: "Key" + key.toUpperCase(), ...init });
}
function selectedTab() {
  return screen.getByRole("tab", { selected: true }).textContent;
}
function currentRow() {
  return document.querySelector("[data-sidebar-item][aria-current]")?.textContent;
}

it.each([
  ["d", "Diff"],
  ["t", "Tests"],
])("opens a review tab with %s and returns with o", async (key, name) => {
  render(<Dashboard />);
  await screen.findByRole("tab", { name: "Overview" });
  press(key);
  expect(selectedTab()).toBe(name);
  press("o");
  expect(selectedTab()).toBe("Overview");
});

it("reads the physical key while a Korean input source is on", async () => {
  render(<Dashboard />);
  await screen.findByRole("tab", { name: "Overview" });
  press("ㅇ", { code: "KeyD" });
  expect(selectedTab()).toBe("Diff");
});

it("walks the sidebar in the order it is shown", async () => {
  render(<Dashboard />);
  await screen.findByRole("button", { name: "feat/vacancy-alerts" });
  const items = [...document.querySelectorAll("[data-sidebar-item]")].map((item) => item.textContent);
  expect(items.slice(0, 2)).toEqual(["Git Graph", "Infrastructure"]);
  expect(items.length).toBeGreaterThan(3);
  const start = items.indexOf(currentRow()!);
  press("j");
  expect(currentRow()).toBe(items[start + 1]);
  press("k");
  expect(currentRow()).toBe(items[start]);
  for (let i = 0; i < items.length; i++) {
    press("k");
  }
  expect(currentRow()).toBe("Git Graph");
});

it("focuses Merge with m and leaves the request to the person", async () => {
  const write = vi.fn(async () => ({}));
  render(<Dashboard write={write} />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  await screen.findByText(/Work report · v2/);
  press("m");
  expect(document.activeElement).toBe(screen.getByRole("button", { name: "Merge" }));
  expect(write).not.toHaveBeenCalled();
});

it("shows why a blocked worktree cannot merge", async () => {
  const read = Dashboard.args.read!;
  render(
    <Dashboard
      read={async (path, signal) => {
        const value = await read(path, signal);
        return path === "reports/vacancy" ? { ...(value as object), state: "draft" } : value;
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  await screen.findByLabelText("Waiting for an updated report.");
  press("m");
  expect(document.activeElement?.getAttribute("aria-label")).toBe("Waiting for an updated report.");
  expect(document.activeElement?.contains(screen.getByRole("button", { name: "Merge" }))).toBe(true);
});

it("stays out of typing, modified keys and open dialogs", async () => {
  render(<Dashboard />);
  fireEvent.click(await screen.findByRole("button", { name: "Agent" }));
  press("d", {}, screen.getByRole("textbox", { name: "Message" }));
  press("d", { metaKey: true });
  press("d", { ctrlKey: true });
  press("d", { shiftKey: true });
  expect(selectedTab()).toBe("Overview");
  fireEvent.click(screen.getByRole("button", { name: "Settings" }));
  press("d", {}, screen.getByRole("dialog"));
  expect(screen.getByRole("tab", { name: "Overview", hidden: true }).getAttribute("aria-selected")).toBe("true");
});
