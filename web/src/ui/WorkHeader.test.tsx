import { Button } from "@openai/apps-sdk-ui/components/Button";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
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
});
