import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { PageHeader } from "./PageHeader";
import { StateBadge, StateDot } from "./StateBadge";

afterEach(cleanup);

describe("PageHeader", () => {
  it("titles the page, with its controls on the right", () => {
    render(
      <PageHeader title="History">
        <button type="button">shop-api</button>
      </PageHeader>,
    );
    expect(screen.getByRole("heading", { level: 1, name: "History" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "shop-api" }).closest(".ph-actions")).toBeTruthy();
  });

  // One toolbar row, as Xcode's: the name on the left, the view switch in
  // the middle, the tools on the right. Tabs never sit with the tools.
  it("puts the view switch in the middle, apart from the tools", () => {
    render(
      <PageHeader title="Agents" views={<nav aria-label="Views" />}>
        <button type="button">Refresh</button>
      </PageHeader>,
    );
    const header = screen.getByRole("banner");
    const parts = Array.from(header.children).map((el) => el.className);
    expect(parts).toEqual(["ph-text", "ph-views", "ph-actions"]);
    expect(screen.getByRole("navigation", { name: "Views" }).closest(".ph-views")).toBeTruthy();
  });

  it("keeps the middle when a page has no views, so the tools stay right", () => {
    render(<PageHeader title="Set up" />);
    const parts = Array.from(screen.getByRole("banner").children).map((el) => el.className);
    expect(parts).toEqual(["ph-text", "ph-views", "ph-actions"]);
  });
});

describe("StateBadge and StateDot", () => {
  it.each([
    ["pass", "secondary"],
    ["fail", "danger"],
    ["warn", "secondary"],
    ["run", "info"],
    ["idle", "secondary"],
    ["busy", "warning"],
    ["caution", "warning"],
    ["draft", "discovery"],
  ] as const)("draws %s as the SDK's %s", (tone, color) => {
    render(<StateBadge label="State" tone={tone} />);
    expect(screen.getByText("State").closest("[data-color]")?.getAttribute("data-color")).toBe(color);
  });

  it("names a dot's state", () => {
    render(<StateDot label="Blocked" tone="fail" />);
    expect(screen.getByRole("img", { name: "Blocked" }).className).toBe("state-dot tone-fail");
  });
});
