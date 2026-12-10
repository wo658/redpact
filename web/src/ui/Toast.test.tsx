import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { Toast, ToastRegion } from "./Toast";

afterEach(cleanup);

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

// As the design draws it: a light box with the kind's mark, a 13px title
// and grey text; only a failure is red and read out at once, and work
// under way spins in place of its mark.
it.each([
  { color: "danger", role: "alert", mark: "toast-mark tone-fail" },
  { color: "warning", role: "status", mark: "toast-mark tone-idle" },
  { color: "success", role: "status", mark: "toast-mark tone-idle" },
  { color: "info", role: "status", mark: "toast-mark tone-run" },
] as const)("draws a $color toast with its mark", ({ color, role, mark }) => {
  render(
    <ToastRegion>
      <Toast color={color} title="Merging" description="Into main" />
    </ToastRegion>,
  );
  const body = screen.getByRole(role, { name: "Merging" });
  const box = body.closest(".toast")!;
  expect(box.getAttribute("data-color")).toBe(color);
  expect(box.querySelector(".toast-mark")?.className).toBe(mark);
  expect(box.querySelector(".toast-title")?.textContent).toBe("Merging");
  expect(box.querySelector(".toast-text")?.textContent).toBe("Into main");
});

it("spins in place of the mark while work is under way", () => {
  render(
    <ToastRegion>
      <Toast color="info" busy title="Merging" />
    </ToastRegion>,
  );
  expect(document.querySelector(".toast-mark .toast-spin")).toBeTruthy();
});
