import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, it, expect } from "vitest";
import type { FileChange } from "@/api/generated/git";
import { FileDiff } from "./file-diff";

afterEach(cleanup);
it.each(["added", "deleted"] as const)("shows a file %s on one side", (status) => {
  const lines = ["hello"];
  render(
    <FileDiff
      initial
      file={{ status, path: "file.txt", old: status === "added" ? null : lines, new: status === "added" ? lines : null }}
    />,
  );
  expect(screen.getByText("hello").closest(status === "added" ? "ins" : "del")).not.toBeNull();
});
it("expands omitted lines and keeps unavailable files distinct from additions", () => {
  const lines = Array.from({ length: 10 }, (_, i) => "same " + i);
  const { rerender } = render(<FileDiff initial file={{ status: "modified", path: "file", old: lines, new: [...lines, "last"] }} />);
  expect(screen.queryByText("same 5")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Show 4 unchanged lines" }));
  expect(screen.getByText("same 5")).toBeDefined();
  rerender(<FileDiff initial file={{ status: "modified", path: "binary", old: null, new: null }} />);
  expect(screen.getByText(/Preview unavailable/)).toBeDefined();
});

it("tracks the selected identifier across visible lines without matching prefixes", () => {
  render(
    <FileDiff initial file={{ path: "src/file.ts", status: "added", old: null, new: ["const count = 2", "const counter = count + 1"] }} />,
  );
  const code = screen.getAllByText("count")[0];
  fireEvent.doubleClick(code);
  expect(screen.getAllByText("count").filter((node) => node.tagName === "MARK")).toHaveLength(2);
  expect(screen.getByText("counter").closest("mark")).toBeNull();
  fireEvent.keyDown(window, { key: "Escape" });
  expect(document.querySelector("mark")).toBeNull();
});

describe("images", () => {
  const old = { blob: "a1", size: 217_000 };
  const next = { blob: "b2", size: 1_100_000 };
  const source = (blob: string) => "/images/" + blob;
  function show(file: Partial<FileChange>) {
    render(<FileDiff initial imageSource={source} file={{ path: "logo.png", status: "modified", old: null, new: null, ...file }} />);
  }
  function load(name: string, width: number, height: number) {
    const image = screen.getByRole("img", { name });
    Object.defineProperties(image, { naturalWidth: { value: width }, naturalHeight: { value: height } });
    fireEvent.load(image);
  }
  // Radix selects a tab on mouse down.
  const pick = (name: string) => fireEvent.mouseDown(screen.getByRole("tab", { name }), { button: 0 });

  it("shows both sides with their pixel and file sizes", () => {
    show({ oldImage: old, newImage: next });
    load("Old logo.png", 3840, 1912);
    load("New logo.png", 7680, 3824);
    expect(screen.getByRole("img", { name: "Old logo.png" }).getAttribute("src")).toBe("/images/a1");
    expect(screen.getByText("3840 × 1912 px · 217 KB")).toBeDefined();
    expect(screen.getByText("7680 × 3824 px · 1.1 MB")).toBeDefined();
    expect(screen.queryByText(/Preview unavailable/)).toBeNull();
  });

  it("swipes between the sides", () => {
    show({ oldImage: old, newImage: next });
    pick("Swipe");
    fireEvent.change(screen.getByRole("slider", { name: "Swipe position" }), { target: { value: "30" } });
    expect(screen.getByRole("img", { name: "Old logo.png" }).style.clipPath).toBe("inset(0px 70% 0px 0px)");
    expect(screen.getByRole("img", { name: "New logo.png" }).style.clipPath).toBe("inset(0px 0px 0px 30%)");
  });

  it("fades one side into the other", () => {
    show({ oldImage: old, newImage: next });
    pick("Onion skin");
    fireEvent.change(screen.getByRole("slider", { name: "New image opacity" }), { target: { value: "25" } });
    expect(screen.getByRole("img", { name: "Old logo.png" }).style.opacity).toBe("0.75");
    expect(screen.getByRole("img", { name: "New logo.png" }).style.opacity).toBe("0.25");
  });

  it.each([
    ["added", { newImage: next }, "New logo.png"],
    ["deleted", { oldImage: old }, "Old logo.png"],
  ] as const)("shows an image %s alone, with nothing to compare", (status, sides, name) => {
    show({ status, ...sides });
    expect(screen.getAllByRole("img").map((image) => image.getAttribute("alt"))).toEqual([name]);
    expect(screen.queryByRole("tab")).toBeNull();
  });

  it("says so when one side is not an image or fails to load", () => {
    show({ oldImage: old });
    expect(screen.getByText("Preview unavailable")).toBeDefined();
    fireEvent.error(screen.getByRole("img", { name: "Old logo.png" }));
    expect(screen.getByText("Couldn’t load image")).toBeDefined();
  });
});
