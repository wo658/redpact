import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { App } from "./app";
import { createChatStore } from "./chat-panel";
import { browser } from "./resume";

// A runtime that can be stopped and replaced under an open dashboard.
let down = false;
let version = "1";
let missing = false;
let stream: EventTarget & { close: () => void };

function answer(url: string) {
  if (url.endsWith("/runtime")) {
    return { version };
  }
  if (url.endsWith("/projects")) {
    return [{ id: "p", name: "Example", repos: [{ id: "r", name: "web", known: true }] }];
  }
  if (url.endsWith("/inbox")) {
    return { rows: ["first", "second"].map((id) => ({ checkoutId: id, branch: id, group: "idle", repoId: "r" })) };
  }
  if (/reports\/\w+$/.test(url)) {
    return {
      id: "first",
      checkoutId: "first",
      state: "draft",
      version: 0,
      versions: [],
      changeRequests: [],
      facts: { base: "main", commits: [], files: { changed: 0, insertions: 0, deletions: 0 } },
    };
  }
  if (/checkouts\/\w+$/.test(url)) {
    return { id: "first", projectId: "p", lastRunId: "run" };
  }
  if (url.endsWith("/runs/run")) {
    return { id: "run", status: "finished", result: "passed", tests: [{ name: "unit", result: "passed", status: "finished" }] };
  }
  return {};
}

beforeEach(() => {
  down = false;
  missing = false;
  version = "1";
  sessionStorage.clear();
  stream = Object.assign(new EventTarget(), { close: vi.fn() });
  vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
  vi.stubGlobal("EventSource", function EventStream() {
    return stream;
  });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (down) {
        throw new TypeError("Failed to fetch");
      }
      if (missing) {
        return Response.json({}, { status: 404 });
      }
      return Response.json(answer(url));
    }),
  );
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function calls(path: string) {
  return vi.mocked(fetch).mock.calls.filter(([url]) => String(url).endsWith(path)).length;
}

async function connect() {
  await act(async () => {
    stream.dispatchEvent(new Event("open"));
    await new Promise((done) => setTimeout(done, 20));
  });
}

async function refetch(path = "/projects") {
  const before = calls(path);
  fireEvent.focus(window);
  await waitFor(() => expect(calls(path)).toBeGreaterThan(before));
  await act(() => new Promise((done) => setTimeout(done, 20)));
}

it("keeps the worktree on screen while the runtime is away", async () => {
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "second" }));
  down = true;
  await refetch();
  expect(screen.queryByText(/Couldn’t load projects/)).toBeNull();
  expect(screen.getByRole("button", { name: "second", current: true })).toBeDefined();
});

it("keeps the test results on screen while the runtime is away", async () => {
  render(<App />);
  fireEvent.mouseDown(await screen.findByRole("tab", { name: "Tests" }));
  expect(await screen.findByText("unit")).toBeDefined();
  down = true;
  await refetch("/runs/run");
  expect(screen.queryByText(/Couldn’t load/)).toBeNull();
  expect(screen.getByText("unit")).toBeDefined();
});

it("still says so when the answer is gone rather than late", async () => {
  render(<App />);
  await screen.findByRole("button", { name: "first" });
  missing = true;
  await refetch();
  expect(await screen.findByText(/Couldn’t load projects/)).toBeDefined();
});

it("reads everything again as soon as the runtime is back", async () => {
  render(<App />);
  await screen.findByRole("button", { name: "first" });
  await connect();
  const before = calls("/projects");
  await connect();
  await waitFor(() => expect(calls("/projects")).toBeGreaterThan(before));
});

it("loads the new page only when another version came back", async () => {
  const reload = vi.spyOn(browser, "reload").mockImplementation(() => {});
  render(<App />);
  await screen.findByRole("button", { name: "first" });
  await connect();
  await connect();
  expect(reload).not.toHaveBeenCalled();
  version = "2";
  await connect();
  await waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
});

it("returns to the same worktree and tab after loading the new page", async () => {
  const reload = vi.spyOn(browser, "reload").mockImplementation(() => {});
  const { unmount } = render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "second" }));
  fireEvent.mouseDown(await screen.findByRole("tab", { name: "Tests" }));
  await connect();
  version = "2";
  await connect();
  await waitFor(() => expect(reload).toHaveBeenCalled());
  unmount();
  render(<App />);
  expect(await screen.findByRole("button", { name: "second", current: true })).toBeDefined();
  expect(screen.getByRole("tab", { name: "Tests" }).getAttribute("aria-selected")).toBe("true");
});

it("waits for a person to finish typing before loading the new page", async () => {
  const reload = vi.spyOn(browser, "reload").mockImplementation(() => {});
  render(<App />);
  await screen.findByRole("button", { name: "first" });
  await connect();
  const field = document.body.appendChild(document.createElement("textarea"));
  field.value = "Please also";
  field.focus();
  version = "2";
  await connect();
  expect(reload).not.toHaveBeenCalled();
  field.remove();
  await waitFor(() => expect(reload).toHaveBeenCalled(), { timeout: 3000 });
});

it("carries agent conversations and drafts over to the new page", () => {
  const store = createChatStore();
  store.update("checkouts/a@1", { draft: "Why?", busy: true });
  const next = createChatStore(JSON.parse(JSON.stringify(store.snapshot())));
  expect(next.get("checkouts/a@1")).toMatchObject({ draft: "Why?", busy: false });
});
