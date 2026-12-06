import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Tabs } from "./Tabs";

afterEach(cleanup);

describe("Tabs", () => {
  it("draws links as tabs, the current one selected, with counts", () => {
    render(
      <Tabs
        label="Work"
        panel="work-panel"
        tabs={[
          { label: "Report", href: "#/work/co-1/report", current: true },
          { label: "Tests", href: "#/work/co-1/tests" },
          { label: "Changes", href: "#/work/co-1/changes", count: 5 },
        ]}
      />,
    );
    expect(screen.getByRole("tablist", { name: "Work" })).toBeTruthy();
    const tabs = screen.getAllByRole("tab");
    expect(tabs.map((t) => [t.textContent, t.getAttribute("href"), t.getAttribute("aria-selected")])).toEqual([
      ["Report", "#/work/co-1/report", "true"],
      ["Tests", "#/work/co-1/tests", "false"],
      ["Changes5", "#/work/co-1/changes", "false"],
    ]);
    expect(tabs[0].getAttribute("aria-controls")).toBe("work-panel");
    expect(tabs[0].className).toContain("is-on");
  });
});
