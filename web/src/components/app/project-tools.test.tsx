import { composeStories } from "@storybook/react-vite";
import * as diagramStories from "./catalog/infra-diagram.stories";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { SetupEditor } from "./setup-editor";
import { rows } from "./review-examples";
import { ConnectRepository, ProjectSettings, Infrastructure } from "./project-tools";

afterEach(cleanup);
const project = { id: "a/b", name: "Redpact", repos: [{ id: "r/1", name: "web", known: true }] };

it("preserves a failed path and only advances after the repository is connected", async () => {
  const write = vi.fn().mockRejectedValueOnce(new Error("Unavailable")).mockResolvedValueOnce({ id: "wt", projectId: "a/b" });
  const done = vi.fn();
  render(<ConnectRepository write={write} onConnected={done} />);
  const input = screen.getByRole("textbox", { name: "Repository path" });
  fireEvent.change(input, { target: { value: "~/work" } });
  fireEvent.click(screen.getByRole("button", { name: "Add repository" }));
  await screen.findByRole("alert");
  expect(done).not.toHaveBeenCalled();
  expect(screen.getByDisplayValue("~/work")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Add repository" }));
  await screen.findByRole("status");
  expect(write).toHaveBeenCalledWith("checkouts", { dir: "~/work" });
  expect(done).toHaveBeenCalledWith(project.id);
});

it("scopes test information and local names to the selected repository", async () => {
  const read = vi.fn(async (path: string) =>
    path.endsWith("/tests")
      ? {
          found: true,
          valid: true,
          workspace: { image: "dev:local" },
          tests: [{ name: "unit", timeout: "4m", uses: ["postgres"], command: "go test" }],
        }
      : { names: ["DB_USER"] },
  );
  render(<ProjectSettings project={project} read={read} dark={true} onDark={vi.fn()} />);
  expect(screen.getByRole("switch", { name: "Dark mode", checked: true })).toBeDefined();
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Tests" }));
  expect(await screen.findByText(/4m.*postgres/)).toBeDefined();
  expect(read).toHaveBeenCalledWith("repos/r%2F1/tests", expect.anything());
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Environment" }));
  expect(await screen.findByText("DB_USER")).toBeDefined();
  expect(screen.getByText("dev:local")).toBeDefined();
  expect(read).toHaveBeenCalledWith("repos/r%2F1/localValues", expect.anything());
});

it("picks a repository's base branch and goes back to the inferred one", async () => {
  // Radix Select asks the browser for pointer capture and scrolling, which jsdom lacks.
  Object.assign(Element.prototype, { hasPointerCapture: () => false, releasePointerCapture() {}, scrollIntoView() {} });
  const choice = { repoId: "r/1", base: "main", chosen: false, branches: ["develop", "main", "origin/develop"] };
  const read = vi.fn(async () => choice);
  const write = vi
    .fn()
    .mockResolvedValueOnce({ ...choice, base: "develop", chosen: true })
    .mockResolvedValueOnce(choice);
  render(<ProjectSettings project={project} read={read} write={write} dark={false} onDark={vi.fn()} />);
  const picker = await screen.findByRole("combobox", { name: "Base branch of web" });
  expect(picker.textContent).toBe("Automatic (main)");
  expect(read).toHaveBeenCalledWith("repos/r%2F1/base", expect.anything());

  fireEvent.click(picker);
  fireEvent.click(await screen.findByRole("option", { name: "develop" }));
  expect(write).toHaveBeenLastCalledWith("repos/r%2F1/base", { branch: "develop" });
  await screen.findByText("develop", { selector: "[data-slot=select-value]" });

  fireEvent.click(screen.getByRole("combobox", { name: "Base branch of web" }));
  // A chosen base hides what Redpact would infer, so the option names none.
  fireEvent.click(await screen.findByRole("option", { name: "Automatic" }));
  expect(write).toHaveBeenLastCalledWith("repos/r%2F1/base");
  await screen.findByText("Automatic (main)", { selector: "[data-slot=select-value]" });
});

it("keeps a chosen branch that is gone visible instead of guessing another", async () => {
  const read = vi.fn(async () => ({ repoId: "r/1", base: "release", chosen: true, branches: ["main"] }));
  render(<ProjectSettings project={project} read={read} write={vi.fn()} dark={false} onDark={vi.fn()} />);
  const picker = await screen.findByRole("combobox", { name: "Base branch of web" });
  expect(picker.textContent).toBe("release (missing)");
});

it("loads a saved project diagram only in a fully sandboxed frame", async () => {
  const read = vi.fn(async (path: string) =>
    path.endsWith("/stack") ? { services: [] } : { url: "/api/v1/projects/a%2Fb/diagram:render?v=1" },
  );
  render(<Infrastructure project={project} read={read} />);
  expect(await screen.findByText("No services")).toBeDefined();
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Diagram" }));
  const frame = await screen.findByTitle("Architecture diagram");
  expect(frame.getAttribute("sandbox")).toBe("");
  expect(frame.getAttribute("src")).toBe("/api/v1/projects/a%2Fb/diagram:render?v=1");
});

it("invalidates a checked proposal when the settings change and prevents applying broken commands", async () => {
  const write = vi.fn().mockResolvedValueOnce({ ok: true, state: "passed" }).mockResolvedValueOnce({ ok: true, state: "broken" });
  render(<SetupEditor trees={[rows[0]]} write={write} onApplied={vi.fn()} />);
  fireEvent.click(screen.getByText("Set up tests"));
  const editor = screen.getByLabelText("Proposed .redpact/settings.json");
  fireEvent.change(editor, { target: { value: "{}" } });
  fireEvent.click(screen.getByRole("button", { name: "Check settings" }));
  expect(await screen.findByRole("button", { name: "Apply settings" })).toBeDefined();
  fireEvent.change(editor, { target: { value: '{"tests":{}}' } });
  expect(screen.queryByRole("button", { name: "Apply settings" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Check settings" }));
  await screen.findByRole("alert");
  expect(screen.queryByRole("button", { name: "Apply settings" })).toBeNull();
  expect(write).toHaveBeenCalledTimes(2);
});

it("previews the HTML diagram in the same sandbox as a saved diagram", () => {
  const { Default } = composeStories(diagramStories);
  render(<Default />);
  const frame = screen.getByTitle("Architecture diagram");
  expect(frame.getAttribute("sandbox")).toBe("");
  expect(frame.getAttribute("src")).toMatch(/^data:text\/html/);
});
