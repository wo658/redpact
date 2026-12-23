import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { GitGraph, FileViewer } from "../git-graph";

afterEach(cleanup);

it("selects a commit from the graph and shows its parents", async () => {
  const commit = { sha: "ab12345", parents: ["0123456"], message: "Fix cache", author: "Alex", at: "2026-12-12", verdict: null };
  const read = vi.fn(async () => ({ files: [], truncated: false }));
  render(<GitGraph graph={{ repoId: "1", repo: "demo", base: "main", branches: [], commits: [commit], truncated: false }} read={read} />);
  fireEvent.click(screen.getByRole("button", { name: /Fix cache/ }));
  expect(await screen.findByText("0123456")).toBeDefined();
});

it("opens a file at a commit and escapes each path segment", async () => {
  const read = vi.fn(async (path: string) => (path.endsWith("/tree") ? { paths: ["src/a #1.ts"] } : { lines: ["const count = 2"] }));
  render(<FileViewer read={read} path="repos/demo/commits/abc" />);
  fireEvent.click(await screen.findByRole("button", { name: "src/a #1.ts" }));
  const line = await screen.findByRole("button", { name: "Line 1" });
  fireEvent.click(line);
  expect(line.getAttribute("aria-pressed")).toBe("true");
  expect(screen.getByText("const").className).toContain("keyword");
  expect(line.parentElement?.textContent).toContain("const count = 2");
  expect(screen.getByRole("button", { name: "src" }).querySelector("img")?.getAttribute("src")).toBeTruthy();
  expect(read).toHaveBeenCalledWith("repos/demo/commits/abc/files/src/a%20%231.ts", expect.anything());
});

it("registers the graph and both detail views", async () => {
  const groups = import.meta.glob<{ default: { title: string } }>("./git*.stories.tsx");
  const stories = await Promise.all(Object.values(groups).map((load) => load()));
  expect(stories.map((story) => story.default.title).toSorted()).toEqual([
    "Redpact/Git Graph/CommitDetail",
    "Redpact/Git Graph/FileViewer",
    "Redpact/Git Graph/Graph",
  ]);
});

it("shows a compact history with persistent detail tabs and keyboard navigation", async () => {
  const { graph, read } = await import("./git-data");
  render(<GitGraph graph={graph} read={read} />);
  expect(screen.getByText("Description")).toBeDefined();
  expect(screen.getByRole("region", { name: "Commit history" }).tabIndex).toBe(0);
  expect(screen.getByRole("separator", { name: "History height" })).toBeDefined();
  const first = screen.getByRole("button", { name: /Notify waiting families/ });
  expect(first.getAttribute("aria-pressed")).toBe("true");
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Changes" }));
  fireEvent.keyDown(first, { key: "ArrowDown" });
  expect(screen.getByRole("button", { name: /Ignore retried signups/ }).getAttribute("aria-pressed")).toBe("true");
  expect(screen.getByRole("tab", { name: "Changes", selected: true })).toBeDefined();
});

it("browses only changed files by folder and replaces the active diff", async () => {
  const { CommitDetail } = await import("../git-graph");
  const { graph } = await import("./git-data");
  const read = async () => ({
    total: { changed: 3, insertions: 9, deletions: 4 },
    truncated: true,
    stats: [
      { path: "src/api/index.ts", insertions: 1, deletions: 1 },
      { path: "tests/index.ts", insertions: 1, deletions: 0 },
    ],
    files: [
      { path: "src/api/index.ts", status: "modified", old: ["old"], new: ["new"] },
      { path: "tests/index.ts", status: "added", old: null, new: ["test change"] },
    ],
  });
  render(<CommitDetail commit={graph.commits[0]} repoId="demo" initial="Changes" read={read} />);
  const folder = await screen.findByRole("button", { name: "src" });
  expect(screen.getByRole("button", { name: "src/api/index.ts", pressed: true })).toBeDefined();
  expect(screen.getByRole("tab", { name: "Changes" }).textContent).toContain("3");
  expect(screen.getByText("+9")).toBeDefined();
  expect(screen.getByText("−4")).toBeDefined();
  expect(screen.getAllByText("−1")).toHaveLength(2);
  expect(screen.queryByText("−0")).toBeNull();
  fireEvent.click(folder);
  expect(within(screen.getByRole("navigation", { name: "Commit files" })).queryByRole("button", { name: "src/api/index.ts" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "tests/index.ts" }));
  expect(screen.queryByText("−1")).toBeNull();
  expect(screen.getByText("test change")).toBeDefined();
  expect(screen.queryByText("old")).toBeNull();
});

it("links the file tree tab to one panel ID", async () => {
  const { CommitDetail } = await import("../git-graph");
  const { graph, read } = await import("./git-data");
  render(<CommitDetail read={read} repoId={graph.repoId} commit={graph.commits[0]} initial="File tree" />);
  const id = screen.getByRole("tab", { name: "File tree" }).getAttribute("aria-controls");
  expect(id).not.toMatch(/\s/);
  expect(screen.getByRole("tabpanel").id).toBe(id);
  await screen.findByRole("navigation", { name: "Commit files" });
});

it("remembers the history height", async () => {
  const saved = new Map<string, string>();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => saved.get(key) ?? null,
    setItem: (key: string, value: string) => saved.set(key, value),
    removeItem: (key: string) => saved.delete(key),
  });
  const { graph, read } = await import("./git-data");
  const handle = () => screen.getByRole("separator", { name: "History height" });
  render(<GitGraph graph={graph} read={read} />);
  fireEvent.keyDown(handle(), { key: "ArrowDown" });
  cleanup();
  render(<GitGraph graph={graph} read={read} />);
  expect(handle().getAttribute("aria-valuenow")).toBe("60");
  fireEvent.doubleClick(handle());
  expect(handle().getAttribute("aria-valuenow")).toBe("55");
  vi.unstubAllGlobals();
});
