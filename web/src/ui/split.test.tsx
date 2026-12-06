import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { resetSplits, savedSplits, SideSplitter, Splitter, useSideSplit, useSplit } from "./split";

afterEach(cleanup);

function Resizable() {
  const [height, handle] = useSplit(296, 120, 640);
  return (
    <>
      <div data-testid="list" style={{ height }} />
      <Splitter label="Resize commit list" {...handle} />
    </>
  );
}

describe("Splitter", () => {
  it("resizes the pane above it with the arrow keys, within its bounds", () => {
    render(<Resizable />);
    const bar = screen.getByRole("separator", { name: "Resize commit list" });
    expect(bar.getAttribute("aria-orientation")).toBe("horizontal");
    expect(bar.getAttribute("aria-valuenow")).toBe("296");
    fireEvent.keyDown(bar, { key: "ArrowDown" });
    expect(bar.getAttribute("aria-valuenow")).toBe("312");
    for (let i = 0; i < 40; i++) {
      fireEvent.keyDown(bar, { key: "ArrowUp" });
    }
    expect(bar.getAttribute("aria-valuenow")).toBe("120");
    expect(screen.getByTestId("list").style.height).toBe("120px");
  });
});

function Sides({ name, side }: { name: string; side: "left" | "right" }) {
  const split = useSideSplit({ name, initial: 260, min: 160, mainMin: 240, side });
  return (
    <div data-testid="box" style={split.style}>
      <SideSplitter label="Resize files" {...split} />
    </div>
  );
}

describe("SideSplitter", () => {
  it("resizes a left pane with the arrow keys, within its bounds, and remembers the width", () => {
    render(<Sides name="files" side="left" />);
    const bar = screen.getByRole("separator", { name: "Resize files" });
    expect(bar.getAttribute("aria-orientation")).toBe("vertical");
    expect(bar.getAttribute("aria-valuenow")).toBe("260");
    fireEvent.keyDown(bar, { key: "ArrowRight" });
    expect(bar.getAttribute("aria-valuenow")).toBe("276");
    for (let i = 0; i < 20; i++) {
      fireEvent.keyDown(bar, { key: "ArrowLeft" });
    }
    expect(bar.getAttribute("aria-valuenow")).toBe("160");
    expect(screen.getByTestId("box").style.getPropertyValue("--side")).toBe("160px");
    cleanup();
    render(<Sides name="files" side="left" />);
    expect(screen.getByRole("separator").getAttribute("aria-valuenow")).toBe("160");
  });

  it("grows a right pane when dragged left and resets on double click", () => {
    render(<Sides name="ask" side="right" />);
    const bar = screen.getByRole("separator", { name: "Resize files" });
    fireEvent.pointerDown(bar, { clientX: 500, pointerId: 1 });
    fireEvent.pointerMove(bar, { clientX: 440, pointerId: 1 });
    fireEvent.pointerUp(bar, { clientX: 440, pointerId: 1 });
    expect(bar.getAttribute("aria-valuenow")).toBe("320");
    fireEvent.keyDown(bar, { key: "ArrowLeft" });
    expect(bar.getAttribute("aria-valuenow")).toBe("336");
    fireEvent.doubleClick(bar);
    expect(bar.getAttribute("aria-valuenow")).toBe("260");
  });
});

describe("resetSplits", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("forgets every width people set, and nothing else the browser keeps", () => {
    const values = new Map([
      ["redpact.split.history-files", "300"],
      ["redpact.theme", "dark"],
    ]);
    vi.stubGlobal("localStorage", {
      get length() {
        return values.size;
      },
      key: (i: number) => [...values.keys()][i] ?? null,
      getItem: (k: string) => values.get(k) ?? null,
      setItem: (k: string, v: string) => void values.set(k, v),
      removeItem: (k: string) => void values.delete(k),
    });
    expect(savedSplits()).toBe(1);
    resetSplits();
    expect(savedSplits()).toBe(0);
    expect(values.has("redpact.split.history-files")).toBe(false);
    expect(values.get("redpact.theme")).toBe("dark");
  });
});
