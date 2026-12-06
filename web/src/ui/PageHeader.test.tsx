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
});

describe("StateBadge and StateDot", () => {
  it.each([
    ["pass", "success"],
    ["fail", "danger"],
    ["warn", "warning"],
    ["run", "info"],
    ["idle", "secondary"],
  ] as const)("draws %s as the SDK's %s", (tone, color) => {
    render(<StateBadge label="State" tone={tone} />);
    expect(screen.getByText("State").closest("[data-color]")?.getAttribute("data-color")).toBe(color);
  });

  it("names a dot's state", () => {
    render(<StateDot label="Blocked" tone="fail" />);
    expect(screen.getByRole("img", { name: "Blocked" }).className).toBe("tone-fail");
  });
});
