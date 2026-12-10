import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Tabs } from "./Tabs";

afterEach(cleanup);

describe("Tabs", () => {
  it("draws links as tabs, the current one selected, with the lines a tab's changes add and remove", () => {
    render(
      <Tabs
        label="Work"
        panel="work-panel"
        tabs={[
          { label: "Report", href: "#/work/co-1/report", current: true },
          { label: "Tests", href: "#/work/co-1/tests" },
          { label: "Diff", href: "#/work/co-1/changes", lines: { added: 312, deleted: 10 } },
        ]}
      />,
    );
    expect(screen.getByRole("tablist", { name: "Work" })).toBeTruthy();
    const tabs = screen.getAllByRole("tab");
    expect(tabs.map((t) => [t.textContent, t.getAttribute("href"), t.getAttribute("aria-selected")])).toEqual([
      ["Report", "#/work/co-1/report", "true"],
      ["Tests", "#/work/co-1/tests", "false"],
      ["Diff+312 −10", "#/work/co-1/changes", "false"],
    ]);
    expect(tabs[0].getAttribute("aria-controls")).toBe("work-panel");
    expect(tabs[0].className).toContain("is-on");
    // A narrow toolbar drops the line counts; the Diff tab shows them too.
    expect(tabs[2].querySelector(".tab-lines")?.textContent).toBe("+312 −10");
  });

  // The Tests tab says why work is blocked before it is opened: a red dot
  // and the count of new failures, named for screen readers.
  it("marks a tab with its new failures", () => {
    render(<Tabs label="Work" panel="p" tabs={[{ label: "Tests", href: "#/t", failures: 2 }]} />);
    const tab = screen.getByRole("tab");
    expect(tab.textContent).toBe("Tests2");
    expect(screen.getByRole("img", { name: "2 new failures" }).closest(".tab")).toBe(tab);
  });

  // While a run is going, the Tests tab counts its finished tests.
  it("shows a run's progress", () => {
    render(<Tabs label="Work" panel="p" tabs={[{ label: "Tests", href: "#/t", progress: { done: 3, total: 5 } }]} />);
    expect(screen.getByRole("tab").textContent).toBe("Tests3/5");
    expect(screen.getByLabelText("3 of 5 tests finished")).toBeTruthy();
  });
});
