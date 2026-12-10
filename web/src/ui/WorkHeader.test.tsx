import { Button } from "@openai/apps-sdk-ui/components/Button";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { type HeaderNav, HeaderNavContext } from "./HeaderNav";
import { WorkHeader } from "./WorkHeader";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("WorkHeader", () => {
  const props = { branch: "feat/order-refund", path: "/w/shop-api-refund" };

  it("names the branch in the heading, alone", () => {
    render(<WorkHeader {...props} />);
    const h1 = screen.getByRole("heading", { level: 1 });
    expect(h1.textContent).toBe("feat/order-refund");
    expect(screen.queryByRole("navigation", { name: "Breadcrumb" })).toBeNull();
    expect(screen.queryByRole("button", { name: "More actions" })).toBeNull();
  });

  // One row, as Xcode's toolbar: the branch, the views in the middle, then
  // the tab's tools, the decision and Ask at the right end.
  it("puts the views in the middle and the tools, then the actions, on the right", () => {
    render(
      <WorkHeader
        {...props}
        views={<nav aria-label="Work">tabs</nav>}
        tools={<Button color="secondary">Run tests</Button>}
        actions={
          <>
            <Button color="secondary">Merge</Button>
            <Button color="secondary">Ask</Button>
          </>
        }
      />,
    );
    const parts = Array.from(screen.getByRole("banner").children).map((el) => el.className);
    expect(parts).toEqual(["ph-text", "ph-views", "ph-actions"]);
    expect(screen.getByRole("navigation", { name: "Work" }).closest(".ph-views")).toBeTruthy();
    const right = screen.getByRole("banner").querySelector(".ph-actions") as HTMLElement;
    expect(
      within(right)
        .getAllByRole("button")
        .map((b) => b.textContent),
    ).toEqual(["Run tests", "Merge", "Ask"]);
  });

  it("copies the branch name and the worktree path from the branch's own menu", async () => {
    const writeText = vi.fn(async () => {});
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    const copied = vi.fn();
    render(<WorkHeader {...props} onCopied={copied} />);

    const h1 = screen.getByRole("heading", { level: 1 });
    fireEvent.keyDown(within(h1).getByRole("button", { name: "feat/order-refund" }), { key: "Enter" });
    const items = await screen.findAllByRole("menuitem");
    expect(items.map((i) => i.textContent)).toEqual(["Copy branch name", "Copy worktree path"]);

    fireEvent.click(screen.getByRole("menuitem", { name: "Copy worktree path" }));
    expect(writeText).toHaveBeenCalledWith("/w/shop-api-refund");
    await vi.waitFor(() => expect(copied).toHaveBeenCalledWith("/w/shop-api-refund"));
  });

  // The branch's menu also moves to the other worktrees, grouped and marked
  // as the sidebar lists them, so the sidebar can stay folded.
  it("lists the worktrees above the copy items and marks the branch's state", async () => {
    const nav: HeaderNav = {
      pages: [],
      work: [
        {
          title: "Needs you",
          rows: [
            { id: "c1", branch: "feat/order-refund", href: "#/work/c1/report", state: { label: "Ready", tone: "pass" }, current: true },
            { id: "c2", branch: "fix/cart", href: "#/work/c2/report", state: { label: "Ready", tone: "pass" }, current: false },
          ],
        },
        {
          title: "In progress",
          rows: [
            { id: "c3", branch: "docs", href: "#/work/c3/tests", state: { label: "Running", tone: "run" }, note: "2m", current: false },
          ],
        },
      ],
    };
    render(
      <HeaderNavContext.Provider value={nav}>
        <WorkHeader {...props} />
      </HeaderNavContext.Provider>,
    );
    const h1 = screen.getByRole("heading", { level: 1 });
    expect(h1.querySelector(".state-dot.tone-pass")?.getAttribute("title")).toBe("Ready");
    expect(screen.getByRole("heading", { level: 1, name: "feat/order-refund" })).toBeTruthy();
    fireEvent.keyDown(within(h1).getByRole("button", { name: "feat/order-refund" }), { key: "Enter" });
    const items = await screen.findAllByRole("menuitem");
    expect(items.map((i) => i.textContent)).toEqual(["feat/order-refund", "fix/cart", "docs2m", "Copy branch name", "Copy worktree path"]);
    expect(items[1].getAttribute("href")).toBe("#/work/c2/report");
    expect(items[0].getAttribute("aria-current")).toBe("page");
    expect(screen.getByText("Needs you")).toBeTruthy();
    expect(screen.getByText("In progress")).toBeTruthy();
  });
});
