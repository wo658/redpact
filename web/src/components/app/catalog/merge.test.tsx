import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { MergeButton } from "../review-toolbar";

afterEach(cleanup);

it("requests a merge directly and prevents repeat requests during delivery", () => {
  const onMerge = vi.fn();
  const { rerender } = render(<MergeButton base="main" disabled={false} merging={false} onMerge={onMerge} />);
  fireEvent.click(screen.getByTitle("Merge into main (Ctrl+Enter)"));
  expect(onMerge).toHaveBeenCalledTimes(1);
  rerender(<MergeButton base="main" disabled={false} merging onMerge={onMerge} />);
  fireEvent.click(screen.getByRole("button", { name: "Merging…" }));
  expect(onMerge).toHaveBeenCalledTimes(1);
});

it.each(["Failed", "Conflict"])("retries a merge after %s", async (variant) => {
  const { composeStories } = await import("@storybook/react-vite");
  const stories = composeStories(await import("./merge.stories"));
  expect(stories).toHaveProperty(variant);
  const Story = stories[variant as keyof typeof stories];
  render(<Story />);
  fireEvent.click(screen.getByRole("button", { name: "Retry merge" }));
  expect(screen.queryByRole("alert")).toBeNull();
  expect(screen.getByRole("button", { name: "Merging…" }).hasAttribute("disabled")).toBe(true);
});
