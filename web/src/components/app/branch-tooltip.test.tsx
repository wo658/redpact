import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Graph } from "@/api/generated/git";
import { SidebarProvider } from "@/components/ui/sidebar";
import { GitGraph } from "./git-graph";
import type { Tree } from "./navigation";
import { Reviews } from "./reviews";
import { ReviewOverview } from "./review-overview";
import { WorktreeHeader } from "./worktree-header";

const branch = "run-worktree-app-in-container";
const tree = { checkoutId: "c1", repoId: "r1", repo: "demo", branch, title: "" } as Tree;
const graph = {
  repoId: "r1",
  repo: "demo",
  base: "main",
  branches: [{ name: branch, sha: "a1" }],
  commits: [{ sha: "a1", parents: [], message: "feat: start", author: "A", at: "2026-12-24T00:00:00Z" }],
  truncated: false,
} as unknown as Graph;

beforeEach(() => {
  vi.useFakeTimers();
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
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it.each([
  { place: "Git graph", view: <GitGraph graph={graph} read={() => new Promise(() => {})} /> },
  {
    place: "worktree header",
    view: (
      <SidebarProvider>
        <WorktreeHeader
          tree={tree}
          busy={false}
          running={false}
          canRemove={false}
          runAll={vi.fn()}
          onHistory={vi.fn()}
          onReveal={vi.fn()}
          onCopy={vi.fn()}
          onRemove={vi.fn()}
        />
      </SidebarProvider>
    ),
  },
  {
    place: "worktree list",
    view: <Reviews trees={[{ ...tree, group: "in_progress" }]} select={vi.fn()} scope="Unmerged" onScope={vi.fn()} />,
  },
  {
    place: "review overview",
    view: (
      <ReviewOverview tree={tree} title="" base="main" tests={0} open={vi.fn()} loading={false} view={null} onStartServices={vi.fn()} />
    ),
  },
])("shows the full branch name inside the page in the $place", ({ view }) => {
  render(view);
  // The browser draws a title in a window of its own, which can outlive the hover.
  expect(document.querySelector(`[title="${branch}"]`)).toBeNull();
  fireEvent.pointerMove(screen.getByText(branch, { selector: ".truncate" }), { pointerType: "mouse" });
  act(() => {
    vi.advanceTimersByTime(1000);
  });
  expect(screen.getByRole("tooltip").textContent).toBe(branch);
});
