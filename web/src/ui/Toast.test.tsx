import { render, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { Toast, ToastRegion } from "./Toast";

it("shows an arrow with an accessible destination for a test result", () => {
  const props = { text: "Tests failed", onDone: () => {}, action: { label: "View log", href: "#/work/a/tests" } };
  render(
    <ToastRegion>
      <Toast {...props} />
    </ToastRegion>,
  );
  const link = screen.getByRole("link", { name: "View log" });
  expect(link.getAttribute("href")).toBe("#/work/a/tests");
  expect(link.textContent).not.toContain("View log");
});
