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
    expect(screen.getByText("Ready").closest("[data-color]")?.getAttribute("data-color")).toBe("success");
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

  it("shows the screen's actions before the More actions menu", () => {
    render(
      <WorkHeader
        {...props}
        actions={
          <>
            <Button color="secondary" variant="ghost">
              Request changes…
            </Button>
            <Button color="primary">Merge</Button>
          </>
        }
      />,
    );
    const names = screen.getAllByRole("button").map((b) => b.getAttribute("aria-label") ?? b.textContent);
    expect(names).toEqual(["Request changes…", "Merge", "More actions"]);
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
