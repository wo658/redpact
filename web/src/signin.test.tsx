import { screen } from "@testing-library/react";
import { expect, it } from "vitest";

it("uses the full-page runtime error state for sign-in recovery", async () => {
  document.body.innerHTML = '<div id="root"></div>';
  await import("./signin");
  const heading = await screen.findByRole("heading", { name: "Sign in to Redpact" });
  expect(heading.closest(".offline")?.querySelector('[data-color="danger"]')).toBeTruthy();
  expect(screen.getByRole("button", { name: "Copy request for agent" })).toBeTruthy();
});
