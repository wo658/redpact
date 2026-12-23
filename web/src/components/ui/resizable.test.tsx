import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { ResizablePane } from "./resizable";

const saved = new Map<string, string>();

beforeEach(() => {
  saved.clear();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => saved.get(key) ?? null,
    setItem: (key: string, value: string) => saved.set(key, value),
    removeItem: (key: string) => saved.delete(key),
  });
  // jsdom has no layout: a pane is as large as its saved size, or 200px.
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
    const size = parseFloat(this.style.getPropertyValue("--pane-size")) || 200;
    return new DOMRect(0, 0, size, size);
  });
  HTMLElement.prototype.setPointerCapture = vi.fn();
  HTMLElement.prototype.hasPointerCapture = () => true;
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function show(edge: "left" | "right" | "bottom") {
  render(
    <ResizablePane name="files" label="File list width" edge={edge} min={100} max={400} data-testid="pane">
      Files
    </ResizablePane>,
  );
  const pane = screen.getByTestId("pane");
  return {
    handle: screen.getByRole("separator", { name: "File list width" }),
    size: () => pane.style.getPropertyValue("--pane-size"),
  };
}

test.each([
  { edge: "right", to: { clientX: 550, clientY: 0 }, want: "250px" },
  { edge: "left", to: { clientX: 550, clientY: 0 }, want: "150px" },
  { edge: "bottom", to: { clientX: 0, clientY: 550 }, want: "250px" },
  { edge: "right", to: { clientX: 5000, clientY: 0 }, want: "400px" },
  { edge: "right", to: { clientX: 0, clientY: 0 }, want: "100px" },
] as const)("dragging the $edge edge to $to.clientX,$to.clientY gives $want", ({ edge, to, want }) => {
  const { handle, size } = show(edge);
  expect(size()).toBe("");
  const from = edge === "bottom" ? { clientX: 0, clientY: 500 } : { clientX: 500, clientY: 0 };
  fireEvent.pointerDown(handle, { button: 0, pointerId: 1, ...from });
  fireEvent.pointerMove(handle, { pointerId: 1, ...to });
  expect(size()).toBe(want);
});

test.each([
  { edge: "right", key: "ArrowRight", want: "216px" },
  { edge: "right", key: "ArrowLeft", want: "184px" },
  { edge: "left", key: "ArrowLeft", want: "216px" },
  { edge: "bottom", key: "ArrowDown", want: "216px" },
  { edge: "right", key: "Home", want: "100px" },
  { edge: "right", key: "End", want: "400px" },
  { edge: "right", key: "ArrowDown", want: "" },
] as const)("$key on the $edge edge gives '$want'", ({ edge, key, want }) => {
  const { handle, size } = show(edge);
  fireEvent.keyDown(handle, { key });
  expect(size()).toBe(want);
});

test("the chosen size returns with the pane until a double click clears it", () => {
  fireEvent.keyDown(show("right").handle, { key: "End" });
  cleanup();
  const { handle, size } = show("right");
  expect(size()).toBe("400px");
  expect(handle.getAttribute("aria-valuenow")).toBe("400");
  fireEvent.doubleClick(handle);
  expect(size()).toBe("");
  cleanup();
  expect(show("right").size()).toBe("");
});

test.each(["wide", "-20", ""])("a saved size of '%s' is ignored", (value) => {
  saved.set("redpact.size.files", value);
  expect(show("right").size()).toBe("");
});
