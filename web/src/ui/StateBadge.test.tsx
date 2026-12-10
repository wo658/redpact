import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { StateTone } from "../model/inbox";
import { StateBadge, StateDot } from "./StateBadge";

afterEach(cleanup);

// Red is kept for what blocks a merge and blue for work under way; passing,
// warning and waiting states are grey, as macOS draws status.
describe("StateBadge", () => {
  it.each<[StateTone, string]>([
    ["pass", "secondary"],
    ["warn", "secondary"],
    ["idle", "secondary"],
    ["info", "secondary"],
    ["run", "info"],
    ["fail", "danger"],
  ])("draws %s work in %s", (tone, color) => {
    render(<StateBadge label="State" tone={tone} />);
    expect(screen.getByText("State").closest("[data-color]")?.getAttribute("data-color")).toBe(color);
  });

  it("draws the dot as a shape named for screen readers", () => {
    render(<StateDot label="Blocked" tone="fail" />);
    const dot = screen.getByRole("img", { name: "Blocked" });
    expect(dot.className).toBe("state-dot tone-fail");
    expect(dot.textContent).toBe("");
  });
});
