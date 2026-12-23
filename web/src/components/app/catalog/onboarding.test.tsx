import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { composeStories } from "@storybook/react-vite";
import { afterEach, expect, it } from "vitest";

import * as services from "./infra-services.stories";
import * as tests from "./settings-tests.stories";
import * as setup from "./onboarding-setup.stories";

afterEach(cleanup);

it("shows what a service is and what uses it without opening anything", () => {
  const { Default } = composeStories(services);
  render(<Default />);
  expect(screen.getByText("Repository nudge · Uses postgres")).toBeDefined();
  expect(screen.getByText("nudge/compose.yml")).toBeDefined();
  expect(screen.getByText("Used by app")).toBeDefined();
});

it("switches repositories to inspect the corresponding test configuration", () => {
  const { Default } = composeStories(tests);
  render(<Default />);
  fireEvent.click(screen.getByRole("button", { name: "web" }));
  expect(screen.getByText("npm run check")).toBeDefined();
  expect(screen.queryByText("go test ./...")).toBeNull();
});

it("requires explicit acceptance before applying a failed setup", () => {
  const { Default } = composeStories(setup);
  render(<Default />);
  fireEvent.click(screen.getByRole("button", { name: "Check settings" }));
  const apply = screen.getByRole("button", { name: "Apply settings" });
  expect(apply.hasAttribute("disabled")).toBe(true);
  fireEvent.click(screen.getByRole("checkbox", { name: "Keep failed test" }));
  fireEvent.click(apply);
  expect(screen.getByText("Settings applied")).toBeDefined();
});

it("never applies settings when the test command could not run", () => {
  const { Default } = composeStories(setup);
  render(<Default tests={[{ name: "unit", command: "go test", result: "runner_failed", exitCode: 127, logTail: "go not found" }]} />);
  fireEvent.click(screen.getByRole("button", { name: "Check settings" }));
  expect(screen.queryByRole("checkbox", { name: "Keep failed test" })).toBeNull();
  expect(screen.getByText("Couldn’t run")).toBeDefined();
  expect(screen.getByRole("button", { name: "Apply settings" }).hasAttribute("disabled")).toBe(true);
});
