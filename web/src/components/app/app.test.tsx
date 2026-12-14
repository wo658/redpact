import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { composeStories } from "@storybook/react-vite";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import * as stories from "./pages/worktree.stories";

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
});

it("keeps the conversation across tabs and isolates worktrees", async () => {
  render(<Dashboard />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/run-history" }));
  expect(screen.getByRole("button", { name: "Merge" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Agent" }));
  const input = screen.getByPlaceholderText("Ask or request a change…");
  fireEvent.change(input, { target: { value: "What changed?" } });
  fireEvent.click(await screen.findByRole("button", { name: /View tests/ }));
  expect(await screen.findByText("go test ./...")).toBeDefined();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByDisplayValue("What changed?")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Send message" }));
  expect(await screen.findByText("What changed?")).toBeDefined();
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Diff" }));
  expect(await screen.findByText("web/src/run-list.tsx")).toBeDefined();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByText("What changed?")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "fix/cache" }));
  expect(screen.queryByText("What changed?")).toBeNull();
  expect(screen.getByRole("button", { name: "Merge" }).hasAttribute("disabled")).toBe(true);
});

it("finds a worktree with the keyboard", async () => {
  render(<Dashboard />);
  await screen.findByRole("button", { name: "fix/cache" });
  fireEvent.keyDown(window, { key: "k", metaKey: true });
  const search = screen.getByRole("textbox");
  fireEvent.change(search, { target: { value: "setup" } });
  fireEvent.keyDown(search, { key: "Enter" });
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByRole("button", { name: "feat/setup" }).getAttribute("aria-current")).toBe("true");
});

it("keeps theme settings accessible", async () => {
  render(<Dashboard />);
  await screen.findByRole("button", { name: "fix/cache" });
  fireEvent.click(screen.getByRole("button", { name: "Settings" }));
  fireEvent.click(screen.getByRole("switch", { name: "Dark mode" }));
  expect(document.documentElement.classList.contains("dark")).toBe(true);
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
  fireEvent.click(await screen.findByRole("button", { name: "fix/cache" }));
  fireEvent.keyDown(screen.getByRole("button", { name: /Switch project/ }), { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitemradio", { name: "Web console" }));
  expect(await within(screen.getByRole("main")).findByText("No unmerged worktrees")).toBeDefined();
  expect(screen.queryByRole("button", { name: "fix/cache" })).toBeNull();
});

it("closes the mobile drawer on selection", async () => {
  vi.stubGlobal("matchMedia", () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
  render(<Dashboard />);
  fireEvent.click(screen.getByRole("button", { name: "Toggle sidebar" }));
  const drawer = await screen.findByRole("dialog");
  fireEvent.click(await within(drawer).findByRole("button", { name: "fix/cache" }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(await screen.findByRole("heading", { name: "fix/cache" })).toBeDefined();
});

it("requests the reviewed version and target only on an explicit merge", async () => {
  const write = vi.fn(async () => ({}));
  render(<Dashboard write={write} />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/run-history" }));
  await screen.findByText(/Work report · v3/);
  expect(write).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Merge" }));
  expect(write).toHaveBeenCalledWith("checkouts/history:deliver", { version: 3, how: "merge", into: "main" });
  const message = await screen.findByText("Merge requested.");
  expect(screen.getByRole("button", { name: "All", pressed: true })).toBeDefined();
  expect(message.closest("[data-sonner-toast]")).not.toBeNull();
});
it("starts a full run from the selected worktree menu", async () => {
  const write = vi.fn(async () => ({ id: "demo" }));
  render(<Dashboard write={write} />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/run-history" }));
  fireEvent.keyDown(screen.getByRole("button", { name: "More actions" }), { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Run all tests" }));
  expect(write).toHaveBeenCalledWith("checkouts/history/runs", { scope: "full" });
  await screen.findByText("Unit tests");
});

it("enables merge again after a fresh full run finishes ready", async () => {
  render(<Dashboard />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/run-history" }));
  await screen.findByText(/Work report · v3/);
  fireEvent.keyDown(screen.getByRole("button", { name: "More actions" }), { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Run all tests" }));
  await screen.findByText("Passed");
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByRole("button", { name: "Merge" }).hasAttribute("disabled")).toBe(false);
});

it("keeps one sidebar toggle in the active header on desktop", async () => {
  render(<Dashboard />);
  await screen.findByRole("button", { name: "feat/run-history" });
  for (const name of ["Git Graph", "feat/run-history"]) {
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
    expect(toggle.classList.contains("aria-expanded:not-hover:bg-transparent")).toBe(true);
    expect(screen.queryByRole("button", { name: "Collapse sidebar" })).toBeNull();
    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
  }
});

it("embeds review tabs and their panel directly in the workspace", async () => {
  render(<Dashboard />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/run-history" }));
  const list = screen.getByRole("tablist");
  expect(list.getAttribute("data-variant")).toBe("default");
  expect(list.closest('[data-slot="card"]')).toBeNull();
  const content = list.closest('[data-slot="tabs"]');
  expect(content?.contains(screen.getByRole("tabpanel"))).toBe(true);
  fireEvent.mouseDown(screen.getByRole("tab", { name: /Diff/ }));
  expect(content?.contains(await screen.findByText("web/src/run-list.tsx"))).toBe(true);
});

it("organizes review facts and configured tests for quick scanning", async () => {
  render(<Dashboard />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/run-history" }));
  expect(await screen.findByText("Base branch")).toBeDefined();
  expect(screen.getByText("8 files")).toBeDefined();
  fireEvent.click(await screen.findByRole("button", { name: /View tests/ }));
  expect(await screen.findByRole("columnheader", { name: "Command" })).toBeDefined();
});

it("opens a filtered review and goes from the report to an inline diff", async () => {
  render(<Dashboard />);
  const queue = within(await screen.findByRole("region", { name: "Worktree list" }));
  fireEvent.click(queue.getByRole("button", { name: "Filter worktrees" }));
  fireEvent.change(queue.getByRole("searchbox"), { target: { value: "history" } });
  expect(queue.queryByText("fix/cache")).toBeNull();
  fireEvent.click(queue.getByText("feat/run-history"));
  expect(await screen.findByRole("heading", { name: "Keep the selected run after refresh" })).toBeDefined();
  expect(screen.getByRole("list", { name: "Commit history" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "View changes" }));
  expect(await screen.findByText("web/src/run-list.tsx")).toBeDefined();
  expect(
    screen
      .getByText((_, node) => node?.tagName === "CODE" && node.textContent?.trim() === "const run = selected ?? runs[0]")
      .closest("ins"),
  ).not.toBeNull();
  expect(
    screen.getByText((_, node) => node?.tagName === "CODE" && node.textContent?.trim() === "const run = runs[0]").closest("del"),
  ).not.toBeNull();
});

it("keeps open pull requests and unfinished work in Unmerged", async () => {
  render(<Dashboard />);
  const inbox = within(await screen.findByRole("region", { name: "Worktree list" }));
  fireEvent.click(inbox.getByRole("button", { name: "Unmerged" }));
  for (const branch of ["feat/run-history", "fix/cache", "feat/setup", "docs/usage", "fix/retry"]) {
    expect(inbox.getByText(branch)).toBeDefined();
  }
  expect(inbox.getByRole("button", { name: /Open PR/ })).toBeDefined();
  expect(inbox.queryByText("feat/logs")).toBeNull();
  fireEvent.click(inbox.getByRole("button", { name: "All" }));
  expect(await inbox.findByRole("button", { name: /Merged/ })).toBeDefined();
  expect(inbox.getByText("feat/logs")).toBeDefined();
});

it("opens the first review beside the queue with Redpact tabs and adjacent actions", async () => {
  render(<Dashboard />);
  expect(await screen.findByRole("heading", { name: "Worktrees" })).toBeDefined();
  const main = within(screen.getByRole("main"));
  expect(await main.findByText("Activity")).toBeDefined();
  expect(main.getByText("Files changed")).toBeDefined();
  expect(main.queryByText("Agents")).toBeNull();
  expect(main.getAllByRole("tab").map((t) => t.textContent)).toEqual(["Overview", "Diff", "Tests"]);
  expect(main.getByRole("tab", { name: "Overview", selected: true })).toBeDefined();
  expect(main.getByRole("button", { name: "Merge" }).classList.contains("bg-primary")).toBe(true);
  expect(main.getByRole("button", { name: "Merge" }).nextElementSibling).toBe(main.getByRole("button", { name: "Agent" }));
});

it("opens the chosen file first and keeps the chat draft across review tabs", async () => {
  render(<Dashboard />);
  fireEvent.click(await screen.findByRole("button", { name: "Agent" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Message" }), { target: { value: "Why?" } });
  fireEvent.click(screen.getByRole("button", { name: /selection.test.ts/ }));
  expect(
    (await screen.findByText("web/src/selection.test.ts")).compareDocumentPosition(screen.getByText("web/src/run-list.tsx")) &
      Node.DOCUMENT_POSITION_FOLLOWING,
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
  expect(screen.getAllByText("+146")).toHaveLength(1);
  expect(screen.getByRole("tabpanel").textContent).toContain("+146−32");
  fireEvent.change(filter, { target: { value: "selection.test" } });
  expect(screen.queryByText("web/src/run-list.tsx")).toBeNull();
  expect(screen.getByRole("button", { name: "Show web/src/selection.test.ts" })).toBeDefined();
  fireEvent.change(filter, { target: { value: "" } });
  expect(screen.getByRole("button", { name: "Show web/src/run-list.tsx" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Show web/src/history.ts" }));
  expect(screen.getByRole("button", { name: "web/src/history.ts" }).getAttribute("aria-expanded")).toBe("true");
  fireEvent.click(screen.getByRole("button", { name: /Commits/ }));
  expect(await screen.findByText("Group recent runs by branch")).toBeDefined();
});

it("shows the complete project sidebar as a standalone story", async () => {
  const sidebar = await import("./reviews.stories");
  const { QueueByStatus } = composeStories(sidebar);
  render(<QueueByStatus />);
  expect(screen.getByRole("button", { name: /Switch project/ })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "fix/cache" }));
  expect(screen.getByRole("button", { name: "fix/cache" }).getAttribute("aria-current")).toBe("true");
  expect(screen.queryByRole("tablist")).toBeNull();
});

it("keeps report evidence, file navigation and test actions in their respective views", async () => {
  render(<Dashboard />);
  expect(await screen.findByRole("region", { name: "Work report" })).toBeDefined();
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Diff" }));
  expect(await screen.findByRole("navigation", { name: "Changed files" })).toBeDefined();
  expect(screen.queryByText(/of 8 reviewed/)).toBeNull();
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Tests" }));
  expect(screen.getByRole("button", { name: "Run history" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Run all tests" }));
  expect(await screen.findByText("Passed")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Agent" }));
  expect(screen.getByRole("heading", { name: "New chat" })).toBeDefined();
  expect(screen.queryByText("Summarize changes")).toBeNull();
  fireEvent.keyDown(screen.getByRole("button", { name: "Suggested questions" }), { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Summarize changes" }));
  expect(screen.getByDisplayValue(/Summarize the changes/)).toBeDefined();
});

it("shows the project and opens repository pages without a shortcut", async () => {
  render(<Dashboard />);
  await screen.findByRole("button", { name: "fix/cache" });
  expect(screen.getByRole("button", { name: /Switch project/ }).textContent).toContain("Redpact");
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
    expect(screen.getByRole("button", { name: repo + " / feat/run-history" }).textContent).toContain(repo);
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
  await screen.findByText(/Work report · v3/);
  expect(screen.getAllByText("Ready")).toHaveLength(1);
  expect(screen.queryByRole("button", { name: "Request changes" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Ask about this report" })).toBeNull();
  expect(screen.getByRole("button", { name: "Agent" })).toBeDefined();
});

it("does not show a zero file count or a dead filter before connecting a project", async () => {
  const { unmount } = render(<NoProjects />);
  await screen.findByText("No projects yet");
  expect(screen.queryByRole("button", { name: "Filter worktrees" })).toBeNull();
  unmount();
  render(<Dashboard initialCheckout="cache" />);
  await screen.findByText("No report yet");
  expect(screen.queryByText("0 files")).toBeNull();
});

it("distinguishes files sharing a basename before opening their diff", async () => {
  const paths = ["packages/workspace/components/billing/index.ts", "packages/workspace/components/profile/index.ts"];
  render(
    <Dashboard
      read={async (path, signal) => {
        if (path === "projects/0/inbox?scope=unmerged") {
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

it("keeps Infrastructure tabs aligned with the worktree toolbar outside scrolling content", async () => {
  render(<Dashboard />);
  const review = await screen.findByRole("tablist", { name: "Review" });
  const toolbar = review.parentElement?.className;
  fireEvent.click(screen.getByRole("button", { name: "Infrastructure" }));
  const tabs = await screen.findByRole("tablist", { name: "Infrastructure" });
  expect(tabs.parentElement?.className).toBe(toolbar);
  expect(tabs.closest(".p-5")).toBeNull();
  expect(screen.getByRole("tabpanel", { name: "Services" }).classList.contains("overflow-auto")).toBe(true);
});

it("tracks unmerged work by default and switches the detail with the list", async () => {
  const read = vi.fn(stories.Overview.args!.read!);
  render(<Dashboard read={read} />);
  const list = within(await screen.findByRole("region", { name: "Worktree list" }));
  expect(list.getByRole("button", { name: "Unmerged", pressed: true })).toBeDefined();
  expect(read).toHaveBeenCalledWith("projects/0/inbox?scope=unmerged", expect.anything());
  expect(list.queryByText("feat/logs")).toBeNull();
  fireEvent.click(list.getByRole("button", { name: "All" }));
  fireEvent.click(await list.findByText("feat/logs"));
  expect(list.getByRole("button", { name: "feat/logs", current: true })).toBeDefined();
  fireEvent.click(list.getByRole("button", { name: "Unmerged" }));
  expect(list.getByRole("button", { name: "feat/run-history", current: true })).toBeDefined();
});

it("keeps All available when a project has only merged work", async () => {
  const { rows } = await import("./review-examples");
  render(
    <Dashboard
      read={async (path, signal) =>
        path.includes("/inbox") ? { rows: rows.filter((row) => row.branch === "feat/logs") } : stories.Overview.args!.read!(path, signal)
      }
    />,
  );
  expect(await screen.findByText("No unmerged worktrees")).toBeDefined();
  expect(screen.queryByRole("button", { name: "Merge" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "All" }));
  expect(await screen.findByRole("button", { name: "feat/logs", current: true })).toBeDefined();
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
          : {},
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

it("opens a merged worktree from a report link even when it is not first", async () => {
  window.history.replaceState(null, "", "#/reports/archive");
  try {
    const { rows } = await import("./review-examples");
    render(
      <Dashboard
        read={async (path, signal) => {
          if (path === "reports/archive") {
            return {
              ...((await stories.Overview.args!.read!("reports/history", signal)) as object),
              checkoutId: "logs",
              id: "archive",
              state: "merged",
            };
          }
          if (path === "checkouts/logs") {
            return { projectId: "0", id: "logs", report: { id: "archive" } };
          }
          if (path === "projects/0/inbox") {
            return { rows: rows.map((t) => (t.checkoutId === "logs" ? { ...t, report: { id: "archive" } } : t)) };
          }
          return stories.Overview.args!.read!(path, signal);
        }}
      />,
    );
    expect(await screen.findByRole("button", { name: "feat/logs", current: true })).toBeDefined();
    expect(screen.getByRole("button", { name: "All", pressed: true })).toBeDefined();
    expect(screen.getByRole("tab", { name: "Overview", selected: true })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Unmerged" }));
    expect(window.location.hash).toBe("");
  } finally {
    window.history.replaceState(null, "", window.location.pathname);
  }
});

it("restores the production theme across reloads", async () => {
  const { App } = await import("./app");
  vi.stubGlobal("fetch", async () => Response.json([]));
  const storage = new Map([["redpact.theme", "dark"]]);
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => storage.get(key),
    setItem: (key: string, value: string) => storage.set(key, value),
  });
  render(<App />);
  await screen.findByText("No projects yet");
  expect(document.documentElement.classList.contains("dark")).toBe(true);
  fireEvent.click(screen.getByRole("button", { name: "Settings" }));
  fireEvent.click(screen.getByRole("switch", { name: "Dark mode" }));
  expect(storage.get("redpact.theme")).toBe("light");
});

it("groups the overview title and branch metadata and keeps merge guidance out of the toolbar", async () => {
  render(
    <Dashboard
      read={async (path, signal) => {
        const data = await stories.Overview.args!.read!(path, signal);
        if (path === "reports/history") {
          const report = data as { facts: object };
          return {
            ...report,
            summary: { format: "text", text: "# feat/run-history" },
            facts: { ...report.facts, verdict: { state: "stale" } },
          };
        }
        return data;
      }}
    />,
  );
  const overview = within(await screen.findByRole("region", { name: "Work report" }));
  await overview.findByText(/Work report · v3/);
  expect(overview.getByRole("heading", { level: 1 }).textContent).not.toContain("#");
  expect(overview.getByRole("heading", { name: "Status" })).toBeDefined();
  expect(overview.getByLabelText("Branch comparison").textContent).toContain("main");
  expect(screen.queryByText("A current full test run is required.")).toBeNull();
  expect(screen.getByRole("button", { name: "Merge" }).getAttribute("aria-description")).toMatch(/full test run/i);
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

it("keeps partial worktree warnings out of both the overview and graph", async () => {
  render(
    <Dashboard
      read={async (path, signal) => {
        const value = await stories.Overview.args!.read!(path, signal);
        return path.includes("/inbox") ? { ...(value as object), warnings: ["missing checkout"] } : value;
      }}
    />,
  );
  await screen.findByText(/Work report · v3/);
  expect(screen.queryByText(/Some worktrees/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Git Graph" }));
  await screen.findByRole("list", { name: "Git graph" });
  expect(screen.queryByText(/Some worktrees/)).toBeNull();
});

it("does not send a change request against the latest version while an earlier version is selected", async () => {
  render(<Dashboard />);
  await screen.findByText(/Work report · v3/);
  fireEvent.click(screen.getByRole("button", { name: "Agent" }));
  const trigger = screen.getByRole("button", { name: "Report version" });
  fireEvent.keyDown(trigger, { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitemradio", { name: /v2/ }));
  expect(screen.getByRole("textbox", { name: "Message" }).hasAttribute("disabled")).toBe(true);
});

it("links only the selected worktree's running app", async () => {
  render(<Dashboard />);
  const link = await screen.findByRole("link", { name: /127.0.0.1:4312/ });
  expect(link.getAttribute("href")).toBe("http://127.0.0.1:4312");
  fireEvent.click(screen.getByRole("button", { name: "fix/cache" }));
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
  const running = { state: "running", host: "127.0.0.1", ports: { 0: 4312 }, checkoutId: "history" };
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
                  { ...running, checkoutId: "cache" },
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
