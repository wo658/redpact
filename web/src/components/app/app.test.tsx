import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { composeStories } from "@storybook/react-vite";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import * as stories from "./pages/worktree.stories";
import { findEnabledButton } from "./enabled-button";

import * as onboarding from "./pages/onboarding.stories";
const { NoProjects, Offline } = composeStories(onboarding);
const { Overview: Dashboard } = composeStories(stories);
beforeEach(() => {
  vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  document.documentElement.classList.remove("dark");
  localStorage.clear();
  sessionStorage.clear();
});

it("keeps the conversation across tabs and isolates worktrees", async () => {
  render(<Dashboard />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  expect(screen.getByRole("button", { name: "Merge" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Agent" }));
  const input = screen.getByPlaceholderText("Ask or request a change…");
  fireEvent.change(input, { target: { value: "What changed?" } });
  fireEvent.click(await screen.findByRole("button", { name: /View tests/ }));
  expect(await screen.findByText("kafka")).toBeDefined();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByDisplayValue("What changed?")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Send message" }));
  expect(await screen.findByText("What changed?")).toBeDefined();
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Diff" }));
  expect(await screen.findByText("src/main/kotlin/waitlist/VacancyAlerts.kt")).toBeDefined();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByText("What changed?")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "fix/duplicate-signup" }));
  expect(screen.queryByText("What changed?")).toBeNull();
  expect(screen.getByRole("button", { name: "Merge" }).hasAttribute("disabled")).toBe(true);
});

it("finds a worktree with the keyboard", async () => {
  render(<Dashboard />);
  await screen.findByRole("button", { name: "fix/duplicate-signup" });
  fireEvent.keyDown(window, { key: "k", metaKey: true });
  const search = screen.getByRole("textbox");
  fireEvent.change(search, { target: { value: "search" } });
  fireEvent.keyDown(search, { key: "Enter" });
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByRole("button", { name: "feat/waitlist-search" }).getAttribute("aria-current")).toBe("true");
});

it("keeps theme settings accessible", async () => {
  render(<Dashboard />);
  await screen.findByRole("button", { name: "fix/duplicate-signup" });
  fireEvent.click(screen.getByRole("button", { name: "Settings" }));
  const themes = within(screen.getByRole("radiogroup", { name: "Theme" }));
  expect(themes.getByRole("radio", { name: "Light", checked: true })).toBeDefined();
  fireEvent.click(themes.getByRole("radio", { name: "Dark" }));
  expect(themes.getByRole("radio", { name: "Dark", checked: true })).toBeDefined();
  expect(document.documentElement.classList.contains("dark")).toBe(true);
});

it("lists the settings sections beside their content", async () => {
  render(<Dashboard />);
  await screen.findByRole("button", { name: "fix/duplicate-signup" });
  fireEvent.click(screen.getByRole("button", { name: "Settings" }));
  const dialog = within(screen.getByRole("dialog", { name: "Settings" }));
  expect(dialog.getByRole("tablist", { name: "Settings" }).getAttribute("aria-orientation")).toBe("vertical");
  fireEvent.mouseDown(dialog.getByRole("tab", { name: "Machine" }));
  expect(dialog.getByRole("tabpanel", { name: "Machine" })).toBeDefined();
});

it("distinguishes an empty project list from a failed request", async () => {
  const { unmount } = render(<NoProjects />);
  expect(await screen.findByText("No projects yet")).toBeDefined();
  unmount();
  render(<Offline />);
  expect(await screen.findByRole("alert")).toBeDefined();
});

it("clears checkout selection when switching projects", async () => {
  render(<Dashboard />);
  fireEvent.click(await screen.findByRole("button", { name: "fix/duplicate-signup" }));
  fireEvent.keyDown(screen.getByRole("button", { name: /Switch project/ }), { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitemradio", { name: "Parent app" }));
  expect(await within(screen.getByRole("main")).findByText("No unmerged worktrees")).toBeDefined();
  expect(screen.queryByRole("button", { name: "fix/duplicate-signup" })).toBeNull();
});

// stubProjects serves two projects, whose order the test may change, and the
// event stream that makes the app read them again.
function stubProjects() {
  const stream = Object.assign(new EventTarget(), { close: vi.fn() });
  vi.stubGlobal("EventSource", function EventStream() {
    return stream;
  });
  const alpha = { id: "a", name: "Alpha", repos: [] };
  const beta = { id: "b", name: "Beta", repos: [] };
  const served = { projects: [alpha, beta], reads: 0 };
  vi.stubGlobal("fetch", async (url: string) => {
    if (url.endsWith("/projects")) {
      served.reads++;
      return Response.json(served.projects);
    }
    return Response.json(url.includes("/inbox") ? { rows: [] } : {});
  });
  async function reorder() {
    served.projects = [beta, alpha];
    const before = served.reads;
    stream.dispatchEvent(new MessageEvent("message", { data: JSON.stringify({ type: "merge.state" }) }));
    await waitFor(() => expect(served.reads).toBeGreaterThan(before));
    await act(async () => {});
  }
  return { reorder };
}

async function pickProject(name: string) {
  fireEvent.keyDown(await screen.findByRole("button", { name: /Switch project/ }), { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitemradio", { name }));
}

it("stays on the project shown first when a merge reorders the projects", async () => {
  const { App } = await import("./app");
  const { reorder } = stubProjects();
  render(<App />);
  await screen.findByRole("button", { name: /Switch project.*Alpha/ });
  await reorder();
  expect(screen.getByRole("button", { name: /Switch project.*Alpha/ })).toBeDefined();
});

it("opens the picked project again after a reload", async () => {
  const { App } = await import("./app");
  stubProjects();
  const { unmount } = render(<App />);
  await pickProject("Beta");
  unmount();
  render(<App />);
  expect(await screen.findByRole("button", { name: /Switch project.*Beta/ })).toBeDefined();
});

it("reloads a tab on its own project when another tab picked a different one", async () => {
  const { App } = await import("./app");
  stubProjects();
  const { unmount } = render(<App />);
  await pickProject("Beta");
  unmount();
  localStorage.setItem("redpact.project", "a");
  render(<App />);
  expect(await screen.findByRole("button", { name: /Switch project.*Beta/ })).toBeDefined();
});

it("opens the first project when the saved one is gone", async () => {
  const { App } = await import("./app");
  stubProjects();
  localStorage.setItem("redpact.project", "removed");
  render(<App />);
  expect(await screen.findByRole("button", { name: /Switch project.*Alpha/ })).toBeDefined();
});

it("closes the mobile drawer on selection", async () => {
  vi.stubGlobal("matchMedia", () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
  render(<Dashboard />);
  fireEvent.click(screen.getByRole("button", { name: "Toggle sidebar" }));
  const drawer = await screen.findByRole("dialog");
  fireEvent.click(await within(drawer).findByRole("button", { name: "fix/duplicate-signup" }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(await screen.findByRole("heading", { name: "fix/duplicate-signup" })).toBeDefined();
});

it("requests the reviewed version and target only on an explicit merge", async () => {
  const write = vi.fn(async () => ({}));
  render(<Dashboard write={write} />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  await screen.findByText(/Work report · v2/);
  expect(write).not.toHaveBeenCalled();
  fireEvent.click(await findEnabledButton("Merge"));
  expect(write).toHaveBeenCalledWith("checkouts/vacancy:deliver", { version: 2, how: "merge", into: "main" });
  const message = await screen.findByText("Merge requested.");
  expect(screen.getByRole("button", { name: "Unmerged", pressed: true })).toBeDefined();
  expect(message.closest("[data-sonner-toast]")).not.toBeNull();
});

// holdReads serves the sample, but reads of the held paths never answer while
// holding is set, as on a slow runtime.
function holdReads(held: RegExp, holding: boolean) {
  const sample = Dashboard.args.read!;
  const state = { holding, waiting: 0 };
  async function read(path: string, signal: AbortSignal) {
    if (state.holding && held.test(path)) {
      state.waiting++;
      return new Promise(() => {});
    }
    return sample(path, signal);
  }
  return { read, state };
}

// Coming back to the window reads the worktree again just before the click
// that brought the person back lands.
it("merges on the first click while the worktree is read again", async () => {
  const write = vi.fn(async () => ({ state: "queued", how: "merge" }));
  const { read, state } = holdReads(/^(checkouts\/vacancy|reports\/vacancy|runs\/[^/]+)$/, false);
  render(<Dashboard read={read} write={write} />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  await screen.findByText(/Work report · v2/);
  await findEnabledButton("Merge");
  state.holding = true;
  fireEvent.focus(window);
  await waitFor(() => expect(state.waiting).toBeGreaterThanOrEqual(3));
  const merge = screen.getByRole("button", { name: "Merge" });
  expect(merge.hasAttribute("disabled")).toBe(false);
  fireEvent.click(merge);
  expect(write).toHaveBeenCalledWith("checkouts/vacancy:deliver", { version: 2, how: "merge", into: "main" });
});

it("keeps merge disabled until the runs are read for the first time", async () => {
  const { read, state } = holdReads(/^runs\/[^/]+$/, true);
  render(<Dashboard read={read} />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  await screen.findByText(/Work report · v2/);
  await waitFor(() => expect(state.waiting).toBeGreaterThan(0));
  expect(screen.getByRole("button", { name: "Merge" }).hasAttribute("disabled")).toBe(true);
});

const origin = "git@github.com:acme/waitlist.git";
function withOptions(options: object, extra: Record<string, unknown> = {}) {
  const read = Dashboard.args.read!;
  return async (path: string, signal: AbortSignal) => {
    if (path === "checkouts/vacancy/deliveryOptions") {
      return options;
    }
    if (path in extra) {
      return extra[path];
    }
    return read(path, signal);
  };
}

it("opens a pull request on origin from the merge options", async () => {
  const write = vi.fn(async () => ({ state: "queued", how: "pr" }));
  render(<Dashboard write={write} />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  await screen.findByText(/Work report · v2/);
  fireEvent.keyDown(await findEnabledButton("Merge options"), { key: "Enter" });
  const item = await screen.findByRole("menuitem", { name: /Open pull request/ });
  expect(item.textContent).toContain(origin);
  fireEvent.click(item);
  expect(write).toHaveBeenCalledWith("checkouts/vacancy:deliver", { version: 2, how: "pr", into: "main", remote: origin });
  expect(await screen.findByText("Pull request requested.")).toBeDefined();
});

it("offers a pull request first when the settings pick it", async () => {
  const write = vi.fn(async () => ({ state: "queued", how: "pr" }));
  render(<Dashboard write={write} read={withOptions({ how: "pr", pr: { available: true, reason: "", remote: origin } })} />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  await screen.findByText(/Work report · v2/);
  fireEvent.click(await findEnabledButton("Open pull request"));
  expect(write).toHaveBeenCalledWith("checkouts/vacancy:deliver", { version: 2, how: "pr", into: "main", remote: origin });
});

it("says why a pull request cannot be opened", async () => {
  const write = vi.fn(async () => ({}));
  const reason = "gh is not signed in";
  render(<Dashboard write={write} read={withOptions({ how: "pr", pr: { available: false, reason, remote: origin } })} />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  await screen.findByText(/Work report · v2/);
  await findEnabledButton("Merge");
  fireEvent.keyDown(await findEnabledButton("Merge options"), { key: "Enter" });
  const item = await screen.findByRole("menuitem", { name: /Open pull request/ });
  expect(item.getAttribute("aria-disabled")).toBe("true");
  expect(item.textContent).toContain(reason);
  fireEvent.click(item);
  expect(write).not.toHaveBeenCalled();
});

it("links the open pull request", async () => {
  const url = "https://github.com/acme/waitlist/pull/42";
  const delivery = { state: "pr_open", how: "pr", into: "main", url };
  const read = Dashboard.args.read!;
  render(
    <Dashboard
      read={async (path, signal) => {
        const value = await read(path, signal);
        if (path === "reports/vacancy") {
          return { ...(value as object), state: "pr_open", delivery };
        }
        return value;
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  const link = await screen.findByRole("link", { name: "View pull request" });
  expect(link.getAttribute("href")).toBe(url);
  expect(screen.queryByRole("button", { name: "Merge" })).toBeNull();
});

it("retries a failed pull request as a pull request", async () => {
  const write = vi.fn(async () => ({ state: "queued", how: "pr" }));
  const read = Dashboard.args.read!;
  const delivery = { state: "failed", how: "pr", into: "main", reason: "push_failed", detail: "push rejected" };
  render(
    <Dashboard
      write={write}
      read={async (path, signal) => {
        if (path === "checkouts/vacancy/deliveryOptions") {
          return { how: "merge", pr: { available: true, reason: "", remote: origin } };
        }
        const value = await read(path, signal);
        if (path === "reports/vacancy") {
          return { ...(value as object), state: "merge_failed", delivery };
        }
        return value;
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  fireEvent.click(await findEnabledButton("Retry pull request"));
  expect(write).toHaveBeenCalledWith("checkouts/vacancy:deliver", { version: 2, how: "pr", into: "main", remote: origin });
});

it("starts a full run from the selected worktree menu", async () => {
  const write = vi.fn(async () => ({ id: "demo" }));
  render(<Dashboard write={write} />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  fireEvent.keyDown(screen.getByRole("button", { name: "More actions" }), { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Run all tests" }));
  expect(write).toHaveBeenCalledWith("checkouts/vacancy:retest", {});
  await screen.findByText("kafka");
});

it("enables merge again after a fresh full run finishes ready", async () => {
  render(<Dashboard />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  await screen.findByText(/Work report · v2/);
  fireEvent.keyDown(screen.getByRole("button", { name: "More actions" }), { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Run all tests" }));
  expect((await screen.findAllByText("Passed")).length).toBeGreaterThan(0);
  expect(screen.queryByRole("dialog")).toBeNull();
  await findEnabledButton("Merge");
});

it("keeps one sidebar toggle in the active header on desktop", async () => {
  render(<Dashboard />);
  await screen.findByRole("button", { name: "feat/vacancy-alerts" });
  for (const name of ["Git Graph", "feat/vacancy-alerts"]) {
    if (name === "Git Graph") {
      fireEvent.keyDown(window, { key: "k", metaKey: true });
      fireEvent.change(screen.getByRole("textbox"), { target: { value: "Git Graph" } });
      fireEvent.keyDown(screen.getByRole("textbox"), { key: "Enter" });
    } else {
      fireEvent.click(screen.getByRole("button", { name }));
    }
    const header = screen.getByRole("main").querySelector("header");
    expect(header).not.toBeNull();
    expect(header?.getAttribute("aria-label")).toBe(name === "Git Graph" ? "Git Graph" : "Worktree");
    const toggle = screen.getByRole("button", { name: "Toggle sidebar" });
    expect(header?.contains(toggle)).toBe(true);
    expect(screen.queryByRole("button", { name: "Collapse sidebar" })).toBeNull();
    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
  }
});

it("organizes review facts and configured tests for quick scanning", async () => {
  render(<Dashboard />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  expect(await screen.findByText("Base branch")).toBeDefined();
  expect(screen.getByText("7 files")).toBeDefined();
  // A worktree with no run yet lists the configured tests.
  fireEvent.click(screen.getByRole("button", { name: "docs/local-setup" }));
  fireEvent.click(await screen.findByRole("button", { name: /View tests/ }));
  expect(await screen.findByRole("columnheader", { name: "Command" })).toBeDefined();
});

it("opens a filtered review and goes from the report to an inline diff", async () => {
  render(<Dashboard />);
  const queue = within(await screen.findByRole("region", { name: "Worktree list" }));
  fireEvent.click(queue.getByRole("button", { name: "Filter worktrees" }));
  fireEvent.change(queue.getByRole("searchbox"), { target: { value: "vacancy" } });
  expect(queue.queryByText("fix/duplicate-signup")).toBeNull();
  fireEvent.click(queue.getByText("feat/vacancy-alerts"));
  expect(await screen.findByRole("heading", { name: "feat/vacancy-alerts" })).toBeDefined();
  expect(screen.getByRole("list", { name: "Commit history" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "View changes" }));
  expect(await screen.findByText("src/main/kotlin/waitlist/VacancyAlerts.kt")).toBeDefined();
  expect(
    screen.getByText((_, node) => node?.tagName === "CODE" && node.textContent?.trim() === "val key = key(daycareId)").closest("ins"),
  ).not.toBeNull();
  expect(
    screen
      .getByText((_, node) => node?.tagName === "CODE" && node.textContent?.trim() === 'val key = "availability:v2:$daycareId"')
      .closest("del"),
  ).not.toBeNull();
});

it("keeps open pull requests and unfinished work in Unmerged", async () => {
  render(<Dashboard />);
  const inbox = within(await screen.findByRole("region", { name: "Worktree list" }));
  fireEvent.click(inbox.getByRole("button", { name: "Unmerged" }));
  for (const branch of ["feat/vacancy-alerts", "fix/duplicate-signup", "feat/waitlist-search", "docs/local-setup", "fix/cache-expiry"]) {
    expect(inbox.getByText(branch)).toBeDefined();
  }
  expect(inbox.getByRole("button", { name: /Open PR/ })).toBeDefined();
  expect(inbox.queryByText("feat/signup-api")).toBeNull();
  fireEvent.click(inbox.getByRole("button", { name: "All" }));
  expect(await inbox.findByRole("button", { name: /Merged/ })).toBeDefined();
  expect(inbox.getByText("feat/signup-api")).toBeDefined();
});

it("opens the chosen file first and keeps the chat draft across review tabs", async () => {
  render(<Dashboard />);
  fireEvent.click(await screen.findByRole("button", { name: "Agent" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Message" }), { target: { value: "Why?" } });
  fireEvent.click(screen.getByRole("button", { name: /VacancyAlertsTest.kt/ }));
  expect(
    (await screen.findByText("src/test/kotlin/waitlist/VacancyAlertsTest.kt")).compareDocumentPosition(
      screen.getByText("src/main/kotlin/waitlist/VacancyAlerts.kt"),
    ) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  expect(screen.getByDisplayValue("Why?")).toBeDefined();
});

it("suppresses the click ring until keyboard navigation resumes", async () => {
  render(<Dashboard />);
  const tab = await screen.findByRole("tab", { name: "Tests" });
  fireEvent.pointerDown(tab);
  fireEvent.mouseDown(tab);
  expect(tab.hasAttribute("data-pointer-focus")).toBe(true);
  fireEvent.keyDown(tab, { key: "ArrowRight" });
  expect(tab.hasAttribute("data-pointer-focus")).toBe(false);
});

it("filters changed files and opens the selected diff after clearing the filter", async () => {
  render(<Dashboard />);
  fireEvent.mouseDown(await screen.findByRole("tab", { name: "Diff" }));
  const filter = await screen.findByRole("searchbox", { name: "Filter files" });
  expect(screen.getAllByText("+50")).toHaveLength(1);
  expect(screen.getByRole("tabpanel").textContent).toContain("+50−6");
  fireEvent.change(filter, { target: { value: "AlertsTest" } });
  expect(screen.queryByText("src/main/kotlin/waitlist/VacancyAlerts.kt")).toBeNull();
  expect(screen.getByRole("button", { name: "Show src/test/kotlin/waitlist/VacancyAlertsTest.kt" })).toBeDefined();
  fireEvent.change(filter, { target: { value: "" } });
  expect(screen.getByRole("button", { name: "Show src/main/kotlin/waitlist/VacancyAlerts.kt" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Show src/main/kotlin/waitlist/Waitlist.kt" }));
  expect(screen.getByRole("button", { name: "src/main/kotlin/waitlist/Waitlist.kt" }).getAttribute("aria-expanded")).toBe("true");
  fireEvent.click(screen.getByRole("button", { name: /Commits/ }));
  expect(await screen.findByText("Add Waitlist.position")).toBeDefined();
});

it("shows the complete project sidebar as a standalone story", async () => {
  const sidebar = await import("./reviews.stories");
  const { QueueByStatus } = composeStories(sidebar);
  render(<QueueByStatus />);
  expect(screen.getByRole("button", { name: /Switch project/ })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "fix/duplicate-signup" }));
  expect(screen.getByRole("button", { name: "fix/duplicate-signup" }).getAttribute("aria-current")).toBe("true");
  expect(screen.queryByRole("tablist")).toBeNull();
});

it("draws 50 worktrees of a group at a time", async () => {
  const { ManyWorktrees } = composeStories(await import("./reviews.stories"));
  render(<ManyWorktrees />);
  const idle = () => screen.getAllByRole("button", { name: /^feat\/idle-/ }).length;
  expect(idle()).toBe(50);
  expect(screen.getByRole("button", { name: /^Idle ?120$/ })).toBeDefined();
  expect(screen.getByRole("button", { name: "fix/blocked" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Show 50 more in Idle" }));
  expect(idle()).toBe(100);
  fireEvent.click(screen.getByRole("button", { name: "Show 20 more in Idle" }));
  expect(idle()).toBe(120);
  expect(screen.queryByRole("button", { name: /^Show \d+ more/ })).toBeNull();
});

it("keeps the selected worktree and filter matches visible past a group's first 50", async () => {
  const { ManyWorktrees } = composeStories(await import("./reviews.stories"));
  render(<ManyWorktrees />);
  expect(screen.queryByRole("button", { name: "feat/idle-110" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Filter worktrees" }));
  fireEvent.change(screen.getByRole("searchbox"), { target: { value: "idle-110" } });
  fireEvent.click(screen.getByRole("button", { name: "feat/idle-110" }));
  fireEvent.change(screen.getByRole("searchbox"), { target: { value: "" } });
  expect(screen.getByRole("button", { name: "feat/idle-110" }).getAttribute("aria-current")).toBe("true");
  expect(screen.getAllByRole("button", { name: /^feat\/idle-/ }).length).toBe(51);
  expect(screen.getByRole("button", { name: "Show 50 more in Idle" })).toBeDefined();
});

it("keeps report evidence, file navigation and test actions in their respective views", async () => {
  render(<Dashboard />);
  expect(await screen.findByRole("region", { name: "Work report" })).toBeDefined();
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Diff" }));
  expect(await screen.findByRole("navigation", { name: "Changed files" })).toBeDefined();
  expect(screen.queryByText(/of 5 reviewed/)).toBeNull();
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Tests" }));
  expect(screen.getByRole("button", { name: "Run history" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Run all tests" }));
  expect((await screen.findAllByText("Passed")).length).toBeGreaterThan(0);
  fireEvent.click(screen.getByRole("button", { name: "Agent" }));
  expect(screen.getByRole("heading", { name: "New chat" })).toBeDefined();
  expect(screen.queryByText("Summarize changes")).toBeNull();
  fireEvent.keyDown(screen.getByRole("button", { name: "Suggested questions" }), { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Summarize changes" }));
  expect(screen.getByDisplayValue(/Summarize the changes/)).toBeDefined();
});

it("shows the project and opens repository pages without a shortcut", async () => {
  render(<Dashboard />);
  await screen.findByRole("button", { name: "fix/duplicate-signup" });
  expect(screen.getByRole("button", { name: /Switch project/ }).textContent).toContain("Daycare waitlist");
  fireEvent.click(screen.getByRole("button", { name: "Git Graph" }));
  expect(await screen.findByRole("list", { name: "Git graph" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Infrastructure" }));
  expect(screen.getByRole("heading", { name: "Infrastructure" })).toBeDefined();
});

it("opens a linked run on the exact checkout, including another project", async () => {
  const read = async (path: string) =>
    (
      {
        projects: ["first", "second"].map((id) => ({ id, name: id, repos: [{ id, name: id, known: true }] })),
        "projects/first/inbox": { rows: [] },
        "projects/second/inbox": {
          rows: [{ checkoutId: "target", branch: "feat/linked", repoId: "second", repo: "second", group: "in_progress" }],
        },
        "runs/previous": {
          id: "previous",
          checkoutId: "target",
          status: "finished",
          tests: [{ name: "Linked test", status: "finished", result: "passed" }],
        },
        "checkouts/target": { id: "target", projectId: "second", repoId: "second" },
        "reports/target": { state: "draft", version: 0, summary: null, facts: {} },
      } as Record<string, unknown>
    )[path] ?? [];
  window.history.replaceState(null, "", "#/runs/previous");
  try {
    render(<Dashboard read={read} />);
    expect(await screen.findByText("Linked test")).toBeDefined();
    expect(screen.getByRole("tab", { name: "Tests", selected: true })).toBeDefined();
    expect(screen.getByRole("button", { name: /Switch project/ }).textContent).toContain("second");
  } finally {
    window.history.replaceState(null, "", window.location.pathname);
  }
});

it("distinguishes equal branch names across repositories in visible text", async () => {
  const { QueueByStatus } = composeStories(await import("./reviews.stories"));
  const { rows } = await import("./review-examples");
  render(
    <QueueByStatus
      trees={["server", "client"].map((repo) => ({ ...rows[0], checkoutId: repo, repo, repoId: repo, title: rows[0].branch }))}
    />,
  );
  for (const repo of ["server", "client"]) {
    expect(screen.getByRole("button", { name: repo + " / feat/vacancy-alerts" }).textContent).toContain(repo);
  }
});
it("does not silently switch to the first worktree when a run link is missing", async () => {
  window.history.replaceState(null, "", "#/runs/unknown");
  try {
    render(<Dashboard />);
    expect((await screen.findByRole("alert")).textContent).toContain("run");
    expect(screen.queryByRole("button", { name: "Merge" })).toBeNull();
  } finally {
    window.history.replaceState(null, "", window.location.pathname);
  }
});

it("shows a single verdict and keeps the primary report actions together", async () => {
  render(<Dashboard />);
  await screen.findByText(/Work report · v2/);
  expect(screen.getAllByText("Ready")).toHaveLength(1);
  expect(screen.queryByRole("button", { name: "Ask about this report" })).toBeNull();
  expect(screen.getByRole("button", { name: "Agent" })).toBeDefined();
});

it("does not show a zero file count or a dead filter before connecting a project", async () => {
  const { unmount } = render(<NoProjects />);
  await screen.findByText("No projects yet");
  expect(screen.queryByRole("button", { name: "Filter worktrees" })).toBeNull();
  unmount();
  render(<Dashboard initialCheckout="docs" />);
  await screen.findByText("No report yet");
  expect(screen.queryByText("0 files")).toBeNull();
});

it("distinguishes files sharing a basename before opening their diff", async () => {
  const paths = ["packages/workspace/components/billing/index.ts", "packages/workspace/components/profile/index.ts"];
  render(
    <Dashboard
      read={async (path, signal) => {
        if (path === "projects/0/inbox") {
          const { rows } = await import("./review-examples");
          return { rows: [{ ...rows[0], files: paths.map((name) => ({ path: name, insertions: 1, deletions: 0 })) }] };
        }
        return stories.Overview.args!.read!(path, signal);
      }}
    />,
  );
  await screen.findByText("Files changed");
  for (const path of paths) {
    const row = screen.getByTitle(path);
    expect(row.textContent).toContain(path.split("/").slice(-2).join("/"));
  }
});

it("tracks unmerged work by default and switches the detail with the list", async () => {
  const read = vi.fn(stories.Overview.args!.read!);
  render(<Dashboard read={read} />);
  const list = within(await screen.findByRole("region", { name: "Worktree list" }));
  expect(list.getByRole("button", { name: "Unmerged", pressed: true })).toBeDefined();
  expect(list.queryByText("feat/signup-api")).toBeNull();
  fireEvent.click(list.getByRole("button", { name: "All" }));
  fireEvent.click(await list.findByText("feat/signup-api"));
  expect(list.getByRole("button", { name: "feat/signup-api", current: true })).toBeDefined();
  fireEvent.click(list.getByRole("button", { name: "Unmerged" }));
  expect(list.getByRole("button", { name: "feat/vacancy-alerts", current: true })).toBeDefined();
});

it("keeps All available when a project has only merged work", async () => {
  const { rows } = await import("./review-examples");
  render(
    <Dashboard
      read={async (path, signal) =>
        path.includes("/inbox")
          ? { rows: rows.filter((row) => row.branch === "feat/signup-api") }
          : stories.Overview.args!.read!(path, signal)
      }
    />,
  );
  expect(await screen.findByText("No unmerged worktrees")).toBeDefined();
  expect(screen.queryByRole("button", { name: "Merge" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "All" }));
  expect(await screen.findByRole("button", { name: "feat/signup-api", current: true })).toBeDefined();
});

it("refreshes the sidebar on Git events and releases the stream on unmount", async () => {
  const { App } = await import("./app");
  const close = vi.fn();
  const stream = Object.assign(new EventTarget(), { close });
  vi.stubGlobal("EventSource", function EventStream() {
    return stream;
  });
  let id = "first";
  vi.stubGlobal("fetch", async (url: string) =>
    Response.json(
      url.endsWith("/projects")
        ? [{ id: "0", name: "Example", repos: [] }]
        : url.includes("/inbox")
          ? { rows: [{ checkoutId: id, branch: id, group: "idle" }] }
          : { facts: { files: {}, commits: [] } },
    ),
  );
  const { unmount } = render(<App />);
  await screen.findByRole("button", { name: "first" });
  id = "second";
  stream.dispatchEvent(new MessageEvent("message", { data: JSON.stringify({ type: "checkout.changed" }) }));
  expect(await screen.findByRole("button", { name: "second" })).toBeDefined();
  unmount();
  expect(close).toHaveBeenCalled();
});

it.each([
  { name: "a worktree picked in the list", pick: true },
  { name: "the worktree shown first", pick: false },
])("keeps tracking $name when it is merged under Unmerged", async ({ pick }) => {
  const { App } = await import("./app");
  const stream = Object.assign(new EventTarget(), { close: vi.fn() });
  vi.stubGlobal("EventSource", function EventStream() {
    return stream;
  });
  let merged = false;
  const rows = () => [
    merged
      ? { checkoutId: "landing", branch: "landing", group: "done", reasons: [{ kind: "merged" }] }
      : { checkoutId: "landing", branch: "landing", group: "needs_you", reasons: [{ kind: "review" }] },
    { checkoutId: "other", branch: "other", group: "idle", reasons: [] },
  ];
  vi.stubGlobal("fetch", async (url: string) =>
    Response.json(
      url.endsWith("/projects")
        ? [{ id: "0", name: "Example", repos: [] }]
        : url.includes("/inbox")
          ? { rows: rows() }
          : { facts: { files: {}, commits: [] } },
    ),
  );
  render(<App />);
  const list = within(await screen.findByRole("region", { name: "Worktree list" }));
  if (pick) {
    fireEvent.click(await list.findByRole("button", { name: "landing" }));
  }
  expect(await list.findByRole("button", { name: "landing", current: true })).toBeDefined();
  merged = true;
  stream.dispatchEvent(new MessageEvent("message", { data: JSON.stringify({ type: "merge.state" }) }));
  expect(await list.findByText("Merged")).toBeDefined();
  expect(list.getByRole("button", { name: "landing", current: true })).toBeDefined();
  expect(list.getByRole("button", { name: "Unmerged", pressed: true })).toBeDefined();
  fireEvent.click(list.getByRole("button", { name: "other" }));
  expect(list.queryByRole("button", { name: "landing" })).toBeNull();
});

it("opens a merged worktree from a report link even when it is not first", async () => {
  window.history.replaceState(null, "", "#/reports/archive");
  try {
    const { rows } = await import("./review-examples");
    render(
      <Dashboard
        read={async (path, signal) => {
          if (path === "reports/archive") {
            return {
              ...((await stories.Overview.args!.read!("reports/vacancy", signal)) as object),
              checkoutId: "signup-api",
              id: "archive",
              state: "merged",
            };
          }
          if (path === "checkouts/signup-api") {
            return { projectId: "0", id: "signup-api", report: { id: "archive" } };
          }
          if (path === "projects/0/inbox") {
            return { rows: rows.map((t) => (t.checkoutId === "signup-api" ? { ...t, report: { id: "archive" } } : t)) };
          }
          return stories.Overview.args!.read!(path, signal);
        }}
      />,
    );
    expect(await screen.findByRole("button", { name: "feat/signup-api", current: true })).toBeDefined();
    expect(screen.getByRole("button", { name: "All", pressed: true })).toBeDefined();
    expect(screen.getByRole("tab", { name: "Overview", selected: true })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Unmerged" }));
    expect(window.location.hash).toBe("");
  } finally {
    window.history.replaceState(null, "", window.location.pathname);
  }
});

// stubSystemTheme answers the dark theme query as an operating system whose
// theme the test may change.
function stubSystemTheme(dark: boolean) {
  const media = Object.assign(new EventTarget(), { matches: dark });
  const other = Object.assign(new EventTarget(), { matches: false });
  vi.stubGlobal("matchMedia", (query: string) => (query === "(prefers-color-scheme: dark)" ? media : other));
  return (value: boolean) =>
    act(() => {
      media.matches = value;
      media.dispatchEvent(new Event("change"));
    });
}

const isDark = () => document.documentElement.classList.contains("dark");

it("follows the system theme until a theme is chosen", async () => {
  const { App } = await import("./app");
  vi.stubGlobal("fetch", async () => Response.json([]));
  const setSystem = stubSystemTheme(true);
  render(<App />);
  await screen.findByText("No projects yet");
  expect(isDark()).toBe(true);
  setSystem(false);
  expect(isDark()).toBe(false);

  fireEvent.click(screen.getByRole("button", { name: "Settings" }));
  expect(screen.getByRole("radio", { name: "System", checked: true })).toBeDefined();
  fireEvent.click(screen.getByRole("radio", { name: "Light" }));
  setSystem(true);
  expect(isDark()).toBe(false);

  fireEvent.click(screen.getByRole("radio", { name: "System" }));
  expect(isDark()).toBe(true);
});

it.each([
  { saved: "dark", system: false, dark: true, name: "Dark" },
  { saved: "light", system: true, dark: false, name: "Light" },
  { saved: "unknown", system: true, dark: true, name: "System" },
])("restores the saved theme $saved across reloads", async ({ saved, system, dark, name }) => {
  const { App } = await import("./app");
  vi.stubGlobal("fetch", async () => Response.json([]));
  stubSystemTheme(system);
  localStorage.setItem("redpact.theme", saved);
  render(<App />);
  await screen.findByText("No projects yet");
  expect(isDark()).toBe(dark);
  fireEvent.click(screen.getByRole("button", { name: "Settings" }));
  expect(screen.getByRole("radio", { name, checked: true })).toBeDefined();
  fireEvent.click(screen.getByRole("radio", { name: dark ? "Light" : "Dark" }));
  expect(localStorage.getItem("redpact.theme")).toBe(dark ? "light" : "dark");
  fireEvent.click(screen.getByRole("radio", { name: "System" }));
  expect(localStorage.getItem("redpact.theme")).toBeNull();
});

it("groups the overview title and branch metadata and keeps merge guidance out of the toolbar", async () => {
  render(
    <Dashboard
      read={async (path, signal) => {
        const data = await stories.Overview.args!.read!(path, signal);
        if (path === "reports/vacancy") {
          const report = data as { facts: object };
          return {
            ...report,
            summary: { format: "text", text: "# feat/vacancy-alerts" },
            facts: { ...report.facts, verdict: { state: "stale" } },
          };
        }
        return data;
      }}
    />,
  );
  const overview = within(await screen.findByRole("region", { name: "Work report" }));
  await overview.findByText(/Work report · v2/);
  expect(overview.getByRole("heading", { level: 1 }).textContent).not.toContain("#");
  expect(overview.getByRole("heading", { name: "Status" })).toBeDefined();
  expect(overview.getByLabelText("Branch comparison").textContent).toContain("main");
  // A stale verdict does not stop a merge: the merge manager tests the
  // merged code itself.
  const merge = await findEnabledButton("Merge");
  expect(merge.getAttribute("aria-description")).toBeNull();
});

it("keeps the long HTML example mounted when opening the Agent panel", async () => {
  const { HtmlReport } = composeStories(stories);
  render(<HtmlReport />);
  const frame = await screen.findByTitle("Work report");
  expect(frame.getAttribute("srcdoc")).toContain("Try a refresh");
  fireEvent.click(screen.getByRole("button", { name: "Agent" }));
  expect(await screen.findByRole("textbox", { name: "Message" })).toBeDefined();
  expect(screen.getByTitle("Work report")).toBe(frame);
});

it("does not take a message about the latest version while an earlier version is selected", async () => {
  render(<Dashboard />);
  await screen.findByText(/Work report · v2/);
  fireEvent.click(screen.getByRole("button", { name: "Agent" }));
  const trigger = screen.getByRole("button", { name: "Report version" });
  fireEvent.keyDown(trigger, { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitemradio", { name: /v1/ }));
  expect(screen.getByRole("textbox", { name: "Message" }).hasAttribute("disabled")).toBe(true);
});

it("links only the selected worktree's running app", async () => {
  render(<Dashboard />);
  const link = await screen.findByRole("link", { name: /127.0.0.1:4312/ });
  expect(link.getAttribute("href")).toBe("http://127.0.0.1:4312");
  fireEvent.click(screen.getByRole("button", { name: "fix/duplicate-signup" }));
  expect(screen.queryByText(/127.0.0.1:4312/)).toBeNull();
});

it("reads a merged HTML report by link after the checkout disappears", async () => {
  window.history.replaceState(null, "", "#/reports/gone");
  try {
    render(
      <Dashboard
        read={async (path, signal) => {
          if (path === "reports/gone") {
            return {
              checkoutId: "gone",
              state: "merged",
              version: 2,
              summary: { format: "html", text: "<p>Saved explanation</p>" },
              facts: { branch: "feat/archive", base: "main", commits: [], files: { changed: 2, insertions: 15, deletions: 4 } },
            };
          }
          if (path === "checkouts/gone") {
            throw new Error("Missing worktree");
          }
          return stories.Overview.args!.read!(path, signal);
        }}
      />,
    );
    const frame = await screen.findByTitle("Work report");
    expect(frame.getAttribute("srcdoc")).toContain("Saved explanation");
    expect(screen.queryByRole("button", { name: "Merge" })).toBeNull();
  } finally {
    window.history.replaceState(null, "", window.location.pathname);
  }
});

it("excludes dependency, base and foreign addresses and keeps failed apps unlinked", async () => {
  const running = { state: "running", host: "127.0.0.1", ports: { 0: 4312 }, checkoutId: "vacancy" };
  render(
    <Dashboard
      read={async (path, signal) => {
        if (path === "projects/0/stack") {
          return {
            services: [
              { name: "db", kind: "container", instances: [running] },
              {
                name: "api",
                kind: "app",
                instances: [
                  { ...running, base: true },
                  { ...running, checkoutId: "signup" },
                  { ...running, commit: "another-repo" },
                  { ...running, state: "failed" },
                ],
              },
            ],
          };
        }
        return stories.Overview.args!.read!(path, signal);
      }}
    />,
  );
  expect(await screen.findByText("Failed")).toBeDefined();
  expect(screen.queryByRole("link", { name: /4312/ })).toBeNull();
});

it("lets every side pane be resized", async () => {
  render(<Dashboard />);
  await screen.findByRole("button", { name: "feat/vacancy-alerts" });
  const sidebar = screen.getByRole("separator", { name: "Sidebar width" });
  fireEvent.keyDown(sidebar, { key: "End" });
  expect(sidebar.closest<HTMLElement>("[data-slot=sidebar-wrapper]")?.style.getPropertyValue("--sidebar-width")).toBe("min(560px, 40vw)");
  fireEvent.doubleClick(sidebar);
  expect(sidebar.closest<HTMLElement>("[data-slot=sidebar-wrapper]")?.style.getPropertyValue("--sidebar-width")).toBe("");
  expect(screen.getByRole("separator", { name: "Details width" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "feat/vacancy-alerts" }));
  fireEvent.click(screen.getByRole("button", { name: "Agent" }));
  expect(screen.getByRole("separator", { name: "Agent chat width" })).toBeDefined();
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Diff" }));
  expect(await screen.findByRole("separator", { name: "File list width" })).toBeDefined();
});
