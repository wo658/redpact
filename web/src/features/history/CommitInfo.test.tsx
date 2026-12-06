import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Client } from "../../api/client";
import { ClientProvider } from "../../api/provider";
import type { FileChange, GraphCommit, WorkItem } from "../../api/types";
import { CommitInfo } from "./CommitInfo";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const NOW = Date.parse("2026-12-04T12:00:00Z");
const commit: GraphCommit = {
  sha: "4532681f00000000000000000000000000000000",
  parents: ["48e82cd800000000000000000000000000000000"],
  message: "Expose POST /orders/{id}/refunds",
  author: "claude",
  at: new Date(NOW - 52 * 60_000).toISOString(),
  verdict: "blocked",
};
const changes: FileChange[] = [{ path: "src/orders/OrderController.kt", status: "modified", old: ["a"], new: ["b"] }];
const client = { getCommitChanges: async () => changes, subscribe: () => () => {} } as unknown as Client;
const wrap = (children: ReactNode) => <ClientProvider client={client}>{children}</ClientProvider>;
const work = { checkoutId: "co-refund", branch: "feat/order-refund" } as WorkItem;

function mount(props: Partial<Parameters<typeof CommitInfo>[0]> = {}) {
  const onSelect = vi.fn();
  render(wrap(<CommitInfo repo="shop" commit={commit} wip={false} w={work} onSelect={onSelect} now={NOW} {...props} />));
  return onSelect;
}

describe("CommitInfo", () => {
  it("heads the commit with its subject, then author, age and short SHA", () => {
    mount();
    expect(screen.getByRole("heading", { level: 2 }).textContent).toBe("Expose POST /orders/{id}/refunds");
    expect(screen.getByText("claude")).toBeTruthy();
    expect(screen.getByText("claude").querySelector(".author-avatar")).toBeTruthy();
    expect(screen.getByText("52m ago")).toBeTruthy();
    expect(screen.getByText("4532681")).toBeTruthy();
  });

  it("copies the full SHA", () => {
    const writeText = vi.fn(async () => {});
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    mount();
    fireEvent.click(screen.getByRole("button", { name: "Copy SHA 4532681" }));
    expect(writeText).toHaveBeenCalledWith(commit.sha);
  });

  it("jumps to a parent", () => {
    const onSelect = mount();
    fireEvent.click(screen.getByRole("button", { name: "Go to parent commit 48e82cd" }));
    expect(onSelect).toHaveBeenCalledWith(commit.parents[0]);
  });

  it("says the commit's own verdict", () => {
    mount();
    expect(screen.getByText("blocked").className).toContain("tone-fail");
  });

  it("links an agent's commit to its review", () => {
    mount();
    expect(screen.getByText("Part of agent work")).toBeTruthy();
    expect(screen.getByRole("link", { name: /Open the review/ }).getAttribute("href")).toBe("#/work/co-refund/report");
  });

  it("leaves the review link out for a commit no agent made", () => {
    mount({ w: undefined });
    expect(screen.queryByText("Part of agent work")).toBeNull();
  });

  it("lists the files the commit changed", async () => {
    mount();
    const tree = await screen.findByRole("tree", { name: "Files this commit changed" });
    expect(within(tree).getByText("OrderController.kt")).toBeTruthy();
  });

  it("names working changes for what they are, with no SHA", () => {
    mount({ wip: true, commit: { ...commit, sha: "wip:co-refund", parents: [commit.sha], verdict: null } });
    expect(screen.getByRole("heading", { level: 2 }).textContent).toBe("Uncommitted changes");
    expect(screen.queryByRole("button", { name: /Copy SHA/ })).toBeNull();
  });
});
