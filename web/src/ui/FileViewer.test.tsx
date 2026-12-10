import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { FileViewer } from "./FileViewer";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("FileViewer", () => {
  // The same bar as over a diff: the path, and nothing else to read. Xcode
  // has no copy button or line count there.
  it("shows one file under a bar with its path only", () => {
    render(<FileViewer path="src/orders/OrderController.kt" lines={["package shop.orders", "", "class OrderController"]} />);
    const viewer = screen.getByRole("region", { name: "File src/orders/OrderController.kt" });
    const path = screen.getByRole("navigation", { name: "Path" });
    expect(Array.from(path.querySelectorAll("span")).map((s) => s.textContent)).toEqual(["src", "orders", "OrderController.kt"]);
    expect(viewer.textContent).toContain("class OrderController");
    expect(screen.queryByText("3 lines")).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("says when the file is not there", () => {
    render(<FileViewer path="gone.ts" lines={null} />);
    expect(screen.getByText("This file is not in this commit.")).toBeTruthy();
  });
});
