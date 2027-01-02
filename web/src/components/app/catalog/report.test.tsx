import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { composeStories } from "@storybook/react-vite";
import { afterEach, expect, it } from "vitest";

import * as reports from "./report.stories";
import * as diffs from "./diff.stories";
import * as tests from "./tests.stories";

afterEach(cleanup);
const { Ready } = composeStories(reports);
const { Changes } = composeStories(diffs);
const { Passed } = composeStories(tests);

it("opens the selected file from the work report", () => {
  render(<Ready />);
  fireEvent.click(screen.getByTitle("web/src/run-list.tsx"));
  expect(screen.getByRole("button", { name: "web/src/run-list.tsx" }).getAttribute("aria-expanded")).toBe("true");
});

it("shows changed files without a review checklist", () => {
  render(<Changes />);
  expect(screen.getByRole("navigation", { name: "Changed files" })).toBeDefined();
  expect(screen.queryByRole("progressbar")).toBeNull();
  expect(screen.getByRole("button", { name: "Show web/src/run-list.test.tsx" }).textContent).toContain("+3");
  expect(screen.queryByText("+0")).toBeNull();
  expect(screen.queryByRole("checkbox", { name: /Reviewed/ })).toBeNull();
  expect(screen.queryByRole("button", { name: /Hide reviewed/ })).toBeNull();
});

it("keeps full diff totals visible when filtering a capped list", () => {
  const { Truncated } = composeStories(diffs);
  render(<Truncated />);
  expect(screen.getByRole("button", { name: /Files/ }).textContent).toContain("3 of 5");
  fireEvent.change(screen.getByRole("searchbox", { name: "Filter files" }), { target: { value: "latest" } });
  expect(screen.getByRole("button", { name: /Files/ }).textContent).toContain("1 of 5");
  expect(screen.getByText("+12")).toBeDefined();
  expect(screen.getByText("−6")).toBeDefined();
});

it("opens the previous failed run and compares it to main", async () => {
  render(<Passed />);
  fireEvent.click(screen.getByRole("button", { name: "Run history" }));
  fireEvent.click(await screen.findByRole("button", { name: /Full run.*failed/ }));
  fireEvent.click(screen.getByRole("button", { name: /Web.*Failed/ }));
  expect(screen.getByText("Passed on main")).toBeDefined();
});

it("warns when the server truncates the diff", () => {
  const { Truncated } = composeStories(diffs);
  render(<Truncated />);
  expect(screen.getByText("Showing part of the changes.")).toBeDefined();
  expect(screen.queryByRole("progressbar")).toBeNull();
});

it("shows the base comparison before expanding a failed test", () => {
  const { NewFailure } = composeStories(tests);
  render(<NewFailure />);
  expect(screen.getByText("Passed on main")).toBeDefined();
});

it("shows a recorded case with its command log", async () => {
  const { NewFailure } = composeStories(tests);
  render(<NewFailure />);
  fireEvent.click(screen.getByRole("button", { name: /Web.*Failed/ }));
  expect(screen.getByText("Expected run 41, received run 42.")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "View log" }));
  expect(await screen.findByText(/FAIL selection.test.ts/)).toBeDefined();
});
it("keeps interactive HTML reports inside opaque CSP frames", () => {
  const { Html } = composeStories(reports);
  render(<Html />);
  const frame = screen.getByTitle("Work report");
  expect(frame.getAttribute("sandbox")).toBe("allow-scripts");
  expect(frame.getAttribute("srcdoc")).toContain("default-src 'none'");
  expect(frame.getAttribute("srcdoc")).toContain("window.redpact.openFile");
});

it("renders Markdown structure while treating embedded HTML as plain text", () => {
  const { Markdown } = composeStories(reports);
  render(<Markdown />);
  expect(screen.getByRole("heading", { name: "Verification" })).toBeDefined();
  expect(screen.getByText("Passed").tagName).toBe("STRONG");
  expect(screen.getByText("run-41").tagName).toBe("CODE");
  expect(screen.getByText("<em>Literal markup</em>")).toBeDefined();
});

it("switches report versions from the title row and marks the current choice", async () => {
  render(<Ready />);
  const trigger = screen.getByRole("button", { name: "Report version" });
  expect(screen.getByRole("heading", { level: 1 }).parentElement?.contains(trigger)).toBe(true);
  expect(trigger.textContent).toContain("v3");
  fireEvent.keyDown(trigger, { key: "Enter" });
  expect(await screen.findByRole("menuitemradio", { name: /v3/, checked: true })).toBeDefined();
  fireEvent.click(screen.getByRole("menuitemradio", { name: /v2/ }));
  expect(await screen.findByText("Initial selection by branch.")).toBeDefined();
  expect(trigger.textContent).toContain("v2");
  fireEvent.keyDown(trigger, { key: "Enter" });
  expect(await screen.findByRole("menuitemradio", { name: /v2/, checked: true })).toBeDefined();
  fireEvent.click(screen.getByRole("menuitemradio", { name: /v3/ }));
  expect(screen.queryByText("Initial selection by branch.")).toBeNull();
  expect(trigger.textContent).toContain("v3");
});

it("sizes the report only from its opaque frame, including when content collapses", () => {
  const { Html } = composeStories(reports);
  render(<Html />);
  const frame = screen.getByTitle("Work report") as HTMLIFrameElement;
  function resize(height: unknown, source = frame.contentWindow, origin = "null") {
    fireEvent(window, new MessageEvent("message", { source, origin, data: { redpact: "report-height", height } }));
  }
  resize(387.2);
  expect(frame.style.height).toBe("388px");
  resize(125);
  resize(800, window);
  resize(850, frame.contentWindow, "https://example.org");
  resize(-45);
  resize(Infinity);
  resize("880");
  expect(frame.style.height).toBe("125px");
});
