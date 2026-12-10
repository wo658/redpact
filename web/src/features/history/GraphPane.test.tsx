import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { GraphCommit, RepoGraph, WorkBoard, WorkItem } from "../../api/types";
import { GraphPane } from "./GraphPane";
import { buildGraphData } from "./graphData";

afterEach(cleanup);

const NOW = Date.parse("2026-12-04T12:00:00Z");
const c = (sha: string, parents: string[], min: number, author = "dev", verdict: GraphCommit["verdict"] = null): GraphCommit => ({
  sha,
  parents,
  message: `Commit ${sha}`,
  author,
  at: new Date(NOW - min * 60_000).toISOString(),
  verdict,
});

// main: m1 - m2 (origin/main); feat/a: a1 (origin/feat/a) - a2, unpushed.
const graph: RepoGraph = {
  repoId: "r1",
  repo: "shop",
  truncated: false,
  base: "main",
  commits: [
    c("a2aaaaaaa", ["a1aaaaaaa"], 6, "claude", "ready"),
    c("m2mmmmmmm", ["m1mmmmmmm"], 20),
    c("a1aaaaaaa", ["m1mmmmmmm"], 50, "claude"),
    c("m1mmmmmmm", [], 120),
  ],
  branches: [
    { name: "main", sha: "m2mmmmmmm", checkoutId: null, remote: false },
    { name: "origin/main", sha: "m2mmmmmmm", checkoutId: null, remote: true },
    { name: "feat/a", sha: "a2aaaaaaa", checkoutId: "co-a", remote: false },
    { name: "origin/feat/a", sha: "a1aaaaaaa", checkoutId: null, remote: true },
  ],
};

const item = {
  checkoutId: "co-a",
  branch: "feat/a",
  title: "feat/a",
  verdict: { state: "ready", reasons: [] },
  delivery: { state: "none" },
  report: null,
  uncommitted: null,
} as unknown as WorkItem;

const board: WorkBoard = { repo: "shop", base: "main", items: [item], warnings: [] };

function mount(selected?: string, onSelect = vi.fn()) {
  const d = buildGraphData(graph, board, true, null);
  render(<GraphPane d={d} selected={selected} onSelect={onSelect} now={NOW} />);
  return onSelect;
}

const rowOf = (message: string) => screen.getByRole("button", { name: new RegExp(`Commit ${message}`) });

describe("GraphPane", () => {
  it("lists every commit with its author, age and short SHA", () => {
    mount();
    const rows = within(screen.getByRole("list", { name: "Commits" })).getAllByRole("button");
    expect(rows.map((r) => r.querySelector(".g-msg .ell")?.textContent)).toEqual([
      "Commit a2aaaaaaa",
      "Commit m2mmmmmmm",
      "Commit a1aaaaaaa",
      "Commit m1mmmmmmm",
    ]);
    const top = rowOf("a2aaaaaaa");
    expect(within(top).getByText("claude")).toBeTruthy();
    expect(within(top).getByText("6m ago")).toBeTruthy();
    expect(within(top).getByText("a2aaaaa")).toBeTruthy();
  });

  it("labels a work branch with its state word in the lane's colour", () => {
    mount();
    const chip = within(rowOf("a2aaaaaaa")).getByText("feat/a").closest(".chip")!;
    expect(chip.classList.contains("ref")).toBe(true);
    expect(chip.textContent).toBe("feat/a·ready");
    expect(chip.querySelector(".tone-info")?.textContent).toBe("ready");
    expect([...chip.classList].some((k) => k.startsWith("ln-"))).toBe(true);
  });

  it("labels the base branch and remote refs without a word", () => {
    mount();
    const row = rowOf("m2mmmmmmm");
    expect(within(row).getByText("main").closest(".chip")?.classList.contains("ln-main")).toBe(true);
    expect(within(row).getByText("origin/main").classList.contains("chip-remote")).toBe(true);
    expect(within(rowOf("a1aaaaaaa")).getByText("origin/feat/a").classList.contains("chip-remote")).toBe(true);
  });

  it("marks commits that are not pushed", () => {
    mount();
    expect(within(rowOf("a2aaaaaaa")).getByRole("img", { name: "Not pushed" })).toBeTruthy();
    expect(within(rowOf("a1aaaaaaa")).queryByRole("img", { name: "Not pushed" })).toBeNull();
    expect(within(rowOf("m2mmmmmmm")).queryByRole("img", { name: "Not pushed" })).toBeNull();
  });

  it("shows which row is selected and selects a row on click", () => {
    const onSelect = mount("m2mmmmmmm");
    expect(rowOf("m2mmmmmmm").getAttribute("aria-pressed")).toBe("true");
    expect(rowOf("a2aaaaaaa").getAttribute("aria-pressed")).toBe("false");
    fireEvent.click(rowOf("a1aaaaaaa"));
    expect(onSelect).toHaveBeenCalledWith("a1aaaaaaa");
  });

  it("moves the selection with the arrow keys", () => {
    const onSelect = mount("m2mmmmmmm");
    const list = screen.getByRole("list", { name: "Commits" });
    fireEvent.keyDown(list, { key: "ArrowDown" });
    expect(onSelect).toHaveBeenLastCalledWith("a1aaaaaaa");
    fireEvent.keyDown(list, { key: "ArrowUp" });
    expect(onSelect).toHaveBeenLastCalledWith("a2aaaaaaa");
  });

  it("draws each row's node in its lane", () => {
    mount();
    const node = rowOf("a1aaaaaaa").querySelector("svg circle");
    expect(node).not.toBeNull();
    expect(node?.getAttribute("class")).toMatch(/^ln-/);
  });
});
