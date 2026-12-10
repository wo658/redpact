import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { FileTree } from "./FileTree";

afterEach(cleanup);

const entries = [
  { path: "src/orders/OrderController.kt", status: "M" as const },
  { path: "src/orders/RefundService.kt", status: "A" as const },
  { path: "src/users/User.kt" },
  { path: "build.gradle.kts" },
];

const rows = () => screen.getAllByRole("treeitem").map((r) => r.textContent);

describe("FileTree", () => {
  // Selection follows focus, as macOS: the page's main list draws its picked
  // row blue until another list takes focus; any other list draws it grey.
  it.each([
    [true, "main"],
    [false, ""],
  ])("marks itself as the page's main list: %s", (main, want) => {
    render(<FileTree label="Files" entries={entries} selected={undefined} onSelect={() => {}} main={main} />);
    expect(screen.getByRole("tree", { name: "Files" }).getAttribute("data-list")).toBe(want);
  });

  it("opens the folders on the way to the selected file; a closed folder counts its changed files", () => {
    render(<FileTree label="Files" entries={entries} selected="src/users/User.kt" onSelect={() => {}} />);
    expect(screen.getByRole("tree", { name: "Files" })).toBeTruthy();
    expect(rows()).toEqual(["src", "orders2", "users", "User.kt", "build.gradle.kts"]);
    expect(screen.getByTitle("2 changed files").textContent).toBe("2");
    const selected = screen.getAllByRole("treeitem").find((r) => r.getAttribute("aria-selected") === "true");
    expect(selected?.textContent).toBe("User.kt");
  });

  it("opens every folder when asked, with each file's change letter and counts", () => {
    const onSelect = vi.fn();
    render(
      <FileTree
        label="Changed files"
        entries={[
          { path: "a/x.ts", status: "M", additions: 3, deletions: 1 },
          { path: "a/y.ts", status: "D" },
        ]}
        selected={undefined}
        onSelect={onSelect}
        expandAll
      />,
    );
    expect(rows()).toEqual(["a", "x.ts+3 −1M", "y.tsD"]);
    expect(screen.getByTitle("Modified").textContent).toBe("M");
    expect(screen.getByTitle("Deleted").textContent).toBe("D");
    fireEvent.click(screen.getByRole("treeitem", { name: /y\.ts/ }));
    expect(onSelect).toHaveBeenCalledWith("a/y.ts");
  });
});
