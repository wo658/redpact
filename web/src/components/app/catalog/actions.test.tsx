import { cleanup, fireEvent, render, screen, within, waitFor } from "@testing-library/react";
import { composeStories } from "@storybook/react-vite";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import * as stories from "../pages/worktree.stories";

const { Overview: Dashboard } = composeStories(stories);
beforeEach(() => {
  vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("restores a draft after visiting another worktree and prevents questions without a report", async () => {
  render(<Dashboard />);
  await screen.findByText(/Work report · v2/);
  fireEvent.click(screen.getByRole("button", { name: "Agent" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Message" }), { target: { value: "Pending question" } });
  fireEvent.click(screen.getByRole("button", { name: "docs/local-setup" }));
  expect(screen.getByRole("button", { name: "Agent" }).hasAttribute("disabled")).toBe(true);
  fireEvent.click(screen.getByRole("button", { name: "feat/vacancy-alerts" }));
  await screen.findByText(/Work report · v2/);
  fireEvent.click(screen.getByRole("button", { name: "Agent" }));
  expect(screen.getByDisplayValue("Pending question")).toBeDefined();
});

it("shows a completed merge and prevents repeat delivery", async () => {
  let delivered = false;
  render(
    <Dashboard
      read={async (path, signal) => {
        const data = await stories.Overview.args!.read!(path, signal);
        return delivered && path === "reports/vacancy" ? { ...(data as object), state: "merged", delivery: { state: "merged" } } : data;
      }}
      write={async () => {
        delivered = true;
        return { state: "queued" };
      }}
    />,
  );
  await screen.findByText(/Work report · v2/);
  // Merge stays disabled until the runs are read too, after the report.
  const merge = screen.getByRole("button", { name: "Merge" });
  await waitFor(() => expect(merge.hasAttribute("disabled")).toBe(false));
  fireEvent.click(merge);
  expect(await within(screen.getByRole("main")).findByText("Merged")).toBeDefined();
  expect(screen.getByRole("button", { name: "Merge" }).hasAttribute("disabled")).toBe(true);
});

it("merges a worktree without a report and follows its delivery", async () => {
  let state = "none";
  const write = vi.fn(async () => {
    state = "merged";
    return { state: "queued", how: "merge" };
  });
  render(
    <Dashboard
      read={async (path, signal) => {
        const data = await stories.Overview.args!.read!(path, signal);
        return path === "reports/docs" ? { ...(data as object), delivery: { state } } : data;
      }}
      write={write}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "docs/local-setup" }));
  // The commits to judge the work by are shown without a report too.
  expect(await screen.findByText("No report yet")).toBeDefined();
  expect(await screen.findByText("Work in progress")).toBeDefined();
  const merge = screen.getByRole("button", { name: "Merge" });
  await waitFor(() => expect(merge.hasAttribute("disabled")).toBe(false));
  fireEvent.click(merge);
  expect(write).toHaveBeenCalledWith("checkouts/docs:deliver", { version: 0, how: "merge", into: "main" });
  expect(await within(screen.getByRole("main")).findByText("Merged")).toBeDefined();
});

it("refreshes an accepted delivery and retries a conflict only on request", async () => {
  const write = vi.fn(async () => ({ state: "queued" }));
  render(
    <Dashboard
      read={async (path, signal) => {
        const data = await stories.Overview.args!.read!(path, signal);
        if (path !== "reports/vacancy" || !write.mock.calls.length) {
          return data;
        }
        return {
          ...(data as object),
          state: "merge_failed",
          delivery: { state: "conflict", conflicts: ["src/index.ts"] },
        };
      }}
      write={write}
    />,
  );
  await screen.findByText(/Work report · v2/);
  fireEvent.click(screen.getByRole("button", { name: "Merge" }));
  expect((await screen.findByRole("alert")).textContent).toContain("src/index.ts");
  expect(write).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole("button", { name: "Retry merge" }));
  expect(write).toHaveBeenCalledTimes(2);
});
