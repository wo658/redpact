import { Button } from "@openai/apps-sdk-ui/components/Button";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { WorkHeader } from "./WorkHeader";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("WorkHeader", () => {
  const props = {
    branch: "feat/order-refund",
    path: "/w/shop-api-refund",
    crumb: [{ label: "Inbox", href: "#/inbox" }, { label: "shop-api" }],
  };

  it("names the branch in the heading, beside its state", () => {
    render(<WorkHeader {...props} state={{ label: "Ready", tone: "pass" }} />);
    const h1 = screen.getByRole("heading", { level: 1 });
    expect(h1.textContent).toBe("feat/order-refund");
    const title = h1.closest(".ph-title") as HTMLElement;
    expect(within(title).getByText("Ready")).toBeTruthy();
    expect(title.querySelector(".tone-pass")).toBeTruthy();
    const crumb = screen.getByRole("navigation", { name: "Breadcrumb" });
    expect(within(crumb).getByRole("link", { name: "Inbox" }).getAttribute("href")).toBe("#/inbox");
    expect(within(crumb).getByText("shop-api")).toBeTruthy();
  });

  it("puts a line under the heading that the primary action can point to", () => {
    render(<WorkHeader {...props} sub="main moved 20m ago" />);
    const sub = screen.getByText("main moved 20m ago");
    expect(sub.id).not.toBe("");
    expect(sub.closest(".ph-text")).toBeTruthy();
  });

  it("keeps More actions by the title and puts the views, then the actions, on the row under it", () => {
    render(
      <WorkHeader
        {...props}
        views={<nav aria-label="Work">tabs</nav>}
        actions={
          <>
            <Button color="primary">Merge</Button>
            <Button color="secondary">Ask</Button>
          </>
        }
      />,
    );
    const title = screen.getByRole("heading", { level: 1 }).closest(".ph-title") as HTMLElement;
    expect(within(title).getByRole("button", { name: "More actions" })).toBeTruthy();
    const row = screen.getByRole("navigation", { name: "Work" }).parentElement as HTMLElement;
    expect(row.className).toBe("work-views");
    const actions = within(row)
      .getAllByRole("button")
      .map((b) => b.textContent);
    expect(actions).toEqual(["Merge", "Ask"]);
  });

  it("copies the branch name and the worktree path from More actions, after the screen's own items", async () => {
    const writeText = vi.fn(async () => {});
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    const copied = vi.fn();
    const merge = vi.fn();
    render(<WorkHeader {...props} menu={[{ label: "Merge anyway", onSelect: merge }]} onCopied={copied} />);

    fireEvent.keyDown(screen.getByRole("button", { name: "More actions" }), { key: "Enter" });
    const items = await screen.findAllByRole("menuitem");
    expect(items.map((i) => i.textContent)).toEqual(["Merge anyway", "Copy branch name", "Copy worktree path"]);

    fireEvent.click(screen.getByRole("menuitem", { name: "Copy worktree path" }));
    expect(writeText).toHaveBeenCalledWith("/w/shop-api-refund");
    await vi.waitFor(() => expect(copied).toHaveBeenCalledWith("/w/shop-api-refund"));
  });
});
