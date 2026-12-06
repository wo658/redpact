import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { FileViewer } from "./FileViewer";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("FileViewer", () => {
  it("shows one file under a bar with its path and line count", () => {
    render(<FileViewer path="src/orders/OrderController.kt" lines={["package shop.orders", "", "class OrderController"]} />);
    const viewer = screen.getByRole("region", { name: "File src/orders/OrderController.kt" });
    expect(viewer.textContent).toContain("src/orders/OrderController.kt");
    expect(screen.getByText("3 lines")).toBeTruthy();
    expect(viewer.textContent).toContain("class OrderController");
  });

  it("copies the path", () => {
    const writeText = vi.fn(async () => {});
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    render(<FileViewer path="a.ts" lines={["x"]} />);
    fireEvent.click(screen.getByRole("button", { name: "Copy path a.ts" }));
    expect(writeText).toHaveBeenCalledWith("a.ts");
    expect(screen.getByText("1 line")).toBeTruthy();
  });

  it("says when the file is not there", () => {
    render(<FileViewer path="gone.ts" lines={null} />);
    expect(screen.getByText("This file is not in this commit.")).toBeTruthy();
  });
});
