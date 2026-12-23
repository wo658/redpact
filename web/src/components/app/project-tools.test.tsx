import { composeStories } from "@storybook/react-vite";
import * as diagramStories from "./catalog/infra-diagram.stories";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Toaster } from "@/components/ui/sonner";
import { afterEach, expect, it, vi } from "vitest";
import { SetupEditor } from "./setup-editor";
import { rows } from "./review-examples";
import { ConnectRepository, ProjectSettings, Infrastructure } from "./project-tools";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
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
      : { names: ["DB_USER"], hints: { DB_USER: "" } },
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

const localValues: Record<string, unknown> = {
  "repos/r%2F1/tests": { found: true, valid: true, tests: [] },
  "repos/r%2F1/localValues": { ok: true, repo: "/web", names: ["API_KEY", "PIN"], hints: { API_KEY: "wxyz", PIN: "" } },
  "repos/r%2F1/localValues/API_KEY": { ok: true, name: "API_KEY", value: "sk-fake-0123456789-wxyz" },
  "repos/r2/tests": { found: true, valid: true, tests: [] },
  "repos/r2/localValues": { ok: true, repo: "/api", names: ["API_KEY"], hints: { API_KEY: "6789" } },
};

async function openEnvironment(
  read = vi.fn(async (path: string) => localValues[path] ?? Promise.reject(new Error("Not found"))),
  write = vi.fn(),
) {
  const two = { ...project, repos: [...project.repos, { id: "r2", name: "api", known: true }] };
  render(
    <>
      <ProjectSettings project={two} read={read} write={write} dark={false} onDark={vi.fn()} initialSection="environment" />
      <Toaster />
    </>,
  );
  await screen.findByText("API_KEY");
  return read;
}

it("shows one local value when asked and hides it again", async () => {
  const read = await openEnvironment();
  expect(screen.getByText("••••••••wxyz")).toBeDefined();
  expect(screen.getByText("••••••••")).toBeDefined();
  expect(read).not.toHaveBeenCalledWith("repos/r%2F1/localValues/API_KEY", expect.anything());

  fireEvent.click(screen.getByRole("button", { name: "Show API_KEY" }));
  expect(await screen.findByText("sk-fake-0123456789-wxyz")).toBeDefined();
  expect(screen.getByText("••••••••")).toBeDefined();
  expect(read).not.toHaveBeenCalledWith("repos/r%2F1/localValues/PIN", expect.anything());

  fireEvent.click(screen.getByRole("button", { name: "Hide API_KEY" }));
  expect(screen.queryByText("sk-fake-0123456789-wxyz")).toBeNull();
  expect(screen.getByText("••••••••wxyz")).toBeDefined();
});

it("hides a shown local value after leaving its tab or repository, or changing a value", async () => {
  Object.assign(Element.prototype, { hasPointerCapture: () => false, releasePointerCapture() {}, scrollIntoView() {} });
  const write = vi.fn(async () => ({ ...(localValues["repos/r%2F1/localValues"] as object) }));
  await openEnvironment(undefined, write);
  const show = async () => {
    fireEvent.click(await screen.findByRole("button", { name: "Show API_KEY" }));
    await screen.findByText("sk-fake-0123456789-wxyz");
  };
  const pick = async (name: string) => {
    fireEvent.click(screen.getByRole("combobox", { name: "Repository" }));
    fireEvent.click(await screen.findByRole("option", { name }));
  };

  await show();
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Tests" }));
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Environment" }));
  expect(await screen.findByText("••••••••wxyz")).toBeDefined();

  await show();
  await pick("api");
  expect(await screen.findByText("••••••••6789")).toBeDefined();
  expect(screen.queryByText("sk-fake-0123456789-wxyz")).toBeNull();
  await pick("web");
  expect(await screen.findByText("••••••••wxyz")).toBeDefined();

  await show();
  fireEvent.change(screen.getByLabelText("Name"), { target: { value: "API_KEY" } });
  fireEvent.change(screen.getByLabelText("Value"), { target: { value: "sk-fake-changed-wxyz" } });
  fireEvent.click(screen.getByRole("button", { name: "Set value" }));
  expect(await screen.findByText("••••••••wxyz")).toBeDefined();
});

it("copies a local value without showing it", async () => {
  const copied: string[] = [];
  vi.stubGlobal(
    "ClipboardItem",
    class {
      constructor(readonly data: Record<string, Promise<Blob>>) {}
    },
  );
  vi.stubGlobal("navigator", {
    clipboard: {
      write: async ([item]: { data: Record<string, Promise<Blob>> }[]) => void copied.push(await (await item.data["text/plain"]).text()),
    },
  });
  await openEnvironment();
  fireEvent.click(screen.getByRole("button", { name: "Copy API_KEY" }));
  await screen.findByText("API_KEY copied");
  expect(copied).toEqual(["sk-fake-0123456789-wxyz"]);
  expect(screen.queryByText("sk-fake-0123456789-wxyz")).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Copy PIN" }));
  await screen.findByText("Couldn’t copy PIN");
  expect(copied).toHaveLength(1);
});

it("keeps a local value hidden when it can’t be read", async () => {
  await openEnvironment();
  fireEvent.click(screen.getByRole("button", { name: "Show PIN" }));
  await screen.findByText("Couldn’t read PIN");
  expect(screen.getByRole("button", { name: "Show PIN" })).toBeDefined();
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

const webApp = {
  name: "web",
  kind: "app",
  repo: "web",
  repoId: "r/1",
  state: "ready",
  detail: "",
  uses: ["postgres"],
  variants: [],
  instances: [],
};
const postgres = {
  name: "postgres",
  kind: "compose",
  repo: "web",
  path: "compose.yml",
  composeService: "db",
  state: "ready",
  detail: "",
  uses: [],
  variants: [],
  instances: [],
};
const stopped = { repoId: "r/1", repo: "/src/web", state: "stopped" };
const live = { ...stopped, state: "running", branch: "main", commit: "abcdef1234", url: "http://127.0.0.1:50001" };
const brokenUpdate = { ...live, update: { commit: "1234567890", state: "failed", detail: "the build exited with code 2" } };

// runtime answers like the API: every read is a new object.
function runtime(app: object, services: object[] = [webApp, postgres]) {
  const state = { app, services, stackFails: false, appFails: false, status: 404 as number | undefined };
  const read = vi.fn(async (path: string): Promise<unknown> => {
    if (path.endsWith("/stack") ? state.stackFails : path.endsWith("/baseApp") && state.appFails) {
      throw Object.assign(new Error("Unavailable"), { status: state.status });
    }
    if (path.endsWith("/diagram")) {
      return { url: "/diagram" };
    }
    return path.endsWith("/stack") ? { services: [...state.services] } : { ok: true, app: { ...state.app } };
  });
  return { state, read };
}
const row = (name: string) => within(screen.getByText(name, { selector: "[data-slot=service-name]" }).closest("li")!);

it("starts, opens and stops an app's base branch app without opening a row", async () => {
  vi.stubGlobal("location", { hostname: "127.0.0.1" });
  const { state, read } = runtime(stopped);
  const write = vi.fn(async (path: string) => {
    state.app = path.endsWith(":start") ? live : stopped;
    return { ok: true, app: state.app };
  });
  render(<Infrastructure project={project} read={read} write={write} />);
  fireEvent.click(await screen.findByRole("button", { name: "Start base app of web" }));
  const link = await screen.findByRole("link", { name: "http://127.0.0.1:50001" });
  expect(link.getAttribute("target")).toBe("_blank");
  // Redpact's own host would hand the app Redpact's token.
  expect(link.getAttribute("href")).toBe("http://localhost:50001");
  expect(write).toHaveBeenCalledWith("repos/r%2F1/baseApp:start", {});
  expect(screen.getByText("main at abcdef1")).toBeDefined();
  fireEvent.click(await screen.findByRole("button", { name: "Stop base app of web" }));
  expect(await screen.findByRole("button", { name: "Start base app of web" })).toBeDefined();
  expect(write).toHaveBeenCalledWith("repos/r%2F1/baseApp:stop", {});
});

it("says why a base branch app's update failed while the last one keeps running", async () => {
  const { read } = runtime(brokenUpdate);
  render(<Infrastructure project={project} read={read} write={vi.fn()} />);
  expect(await screen.findByText("1234567 failed")).toBeDefined();
  expect(screen.getByText("Retries when main moves")).toBeDefined();
  expect(screen.getByRole("region", { name: "Why web failed" }).textContent).toBe("the build exited with code 2");
  expect(screen.getByText("Running")).toBeDefined();
  expect(screen.getByRole("link", { name: "http://127.0.0.1:50001" })).toBeDefined();
});

it("keeps an app's row while the runtime is away", async () => {
  const { state, read } = runtime(live);
  const { rerender } = render(<Infrastructure project={project} read={read} write={vi.fn()} />);
  await screen.findByRole("link", { name: "http://127.0.0.1:50001" });
  // A runtime that is not there answers with no status at all.
  state.status = undefined;
  state.appFails = true;
  const reads = read.mock.calls.length;
  rerender(<Infrastructure project={project} read={read} write={vi.fn()} revision={1} />);
  await waitFor(() => expect(read.mock.calls.length).toBeGreaterThan(reads));
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(screen.getByRole("link", { name: "http://127.0.0.1:50001" })).toBeDefined();
});

it.each([
  ["an app", { ...stopped, state: "failed", detail: "the repository has no base branch" }, "Failed"],
  ["an update", { ...live, update: { commit: "", state: "failed", detail: "the repository has no base branch" } }, "Update failed"],
])("promises no retry when %s failed without a commit", async (_, app, title) => {
  const { read } = runtime(app);
  render(<Infrastructure project={project} read={read} write={vi.fn()} />);
  expect(await screen.findByText(title)).toBeDefined();
  expect(screen.getByText("the repository has no base branch")).toBeDefined();
  expect(screen.queryByText(/Retries when/)).toBeNull();
  // Stop also gives up on an app that failed.
  expect(screen.getByRole("button", { name: "Stop base app of web" })).toBeDefined();
});

it.each([
  ["a failed app", { ...stopped, state: "failed", commit: "1234567890", detail: "the build exited with code 2" }],
  ["a failed update", brokenUpdate],
])("tries %s again and keeps the keyboard on its row", async (_, app) => {
  const { state, read } = runtime(app);
  const write = vi.fn(async () => {
    state.app = live;
    return { ok: true, app: live };
  });
  render(<Infrastructure project={project} read={read} write={write} />);
  const retry = await screen.findByRole("button", { name: "Try again for web" });
  retry.focus();
  fireEvent.click(retry);
  fireEvent.click(retry);
  await waitFor(() => expect(screen.queryByRole("button", { name: "Try again for web" })).toBeNull());
  expect(write.mock.calls).toEqual([["repos/r%2F1/baseApp:start", {}]]);
  expect(document.activeElement).toBe(screen.getByText("web", { selector: "[data-slot=service-name]" }).closest("li"));
});

it("shows a refused action until the app changes, and does not bring it back", async () => {
  const { state, read } = runtime(brokenUpdate);
  const write = vi.fn().mockRejectedValue(new Error("Refused"));
  const { rerender } = render(<Infrastructure project={project} read={read} write={write} />);
  fireEvent.click(await screen.findByRole("button", { name: "Try again for web" }));
  expect((await screen.findByText("Couldn’t try again.")).getAttribute("role")).toBe("status");
  state.app = live;
  rerender(<Infrastructure project={project} read={read} write={write} revision={1} />);
  await waitFor(() => expect(screen.queryByText("Couldn’t try again.")).toBeNull());
  state.app = brokenUpdate;
  rerender(<Infrastructure project={project} read={read} write={write} revision={2} />);
  await screen.findByText("1234567 failed");
  expect(screen.queryByText("Couldn’t try again.")).toBeNull();
});

it("keeps the answer of an action while an older read is still on its way", async () => {
  const { state, read } = runtime(stopped);
  render(
    <Infrastructure
      project={project}
      read={read}
      write={async () => {
        // The reads after the action never come back.
        read.mockImplementation(() => new Promise(() => {}));
        return { ok: true, app: live };
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Start base app of web" }));
  expect(await screen.findByRole("button", { name: "Stop base app of web" })).toBeDefined();
  expect(state.app).toBe(stopped);
});

it("keeps rows and alerts in place while it reads again", async () => {
  const { state, read } = runtime(live);
  const { rerender } = render(<Infrastructure project={project} read={read} write={vi.fn()} />);
  const link = await screen.findByRole("link", { name: "http://127.0.0.1:50001" });
  rerender(<Infrastructure project={project} read={read} write={vi.fn()} revision={1} />);
  expect(screen.getByRole("link", { name: "http://127.0.0.1:50001" })).toBe(link);
  await waitFor(() => expect(read.mock.calls.filter(([path]) => path.endsWith("/stack"))).toHaveLength(2));

  state.appFails = true;
  rerender(<Infrastructure project={project} read={read} write={vi.fn()} revision={2} />);
  expect(await screen.findByText("Couldn’t read the base app.")).toBeDefined();
  expect(row("web").queryByRole("button")).toBeNull();

  state.stackFails = true;
  rerender(<Infrastructure project={project} read={read} write={vi.fn()} revision={3} />);
  await screen.findByText(/Couldn’t load services/);
  rerender(<Infrastructure project={project} read={read} write={vi.fn()} revision={4} />);
  expect(screen.getByText(/Couldn’t load services/)).toBeDefined();
  expect(screen.queryByLabelText("Loading services")).toBeNull();
});

it("keeps the diagram's frame while it reads again", async () => {
  const { read } = runtime(live);
  const { rerender } = render(<Infrastructure project={project} read={read} />);
  fireEvent.mouseDown(await screen.findByRole("tab", { name: "Diagram" }));
  const frame = await screen.findByTitle("Architecture diagram");
  rerender(<Infrastructure project={project} read={read} revision={1} />);
  expect(screen.getByTitle("Architecture diagram")).toBe(frame);
});

it("offers no control for an app it cannot run, and one per repository", async () => {
  const two = {
    ...project,
    repos: [
      { id: "r/1", name: "web", known: true },
      { id: "r/2", name: "docs", known: false },
    ],
  };
  const { read } = runtime(live, [
    { ...webApp, name: "docs", repo: "docs", repoId: "r/2" },
    { ...webApp, name: "orphan", repo: "gone", repoId: undefined },
    webApp,
    { ...webApp, name: "web-admin" },
  ]);
  render(<Infrastructure project={two} read={read} write={vi.fn()} />);
  await screen.findByRole("button", { name: "Stop base app of web" });
  expect(screen.getAllByRole("button")).toHaveLength(1);
  expect(row("docs").getByText("Not connected")).toBeDefined();
  expect(row("orphan").getByText("Base app unavailable")).toBeDefined();
  expect(row("web-admin").getByText("Same base app as web")).toBeDefined();
  expect(read.mock.calls.filter(([path]) => path.endsWith("/baseApp"))).toHaveLength(1);
});

it("does not call an app running when Docker is unreachable", async () => {
  const { read } = runtime(live, [webApp, { ...postgres, state: "down", detail: "Docker is not reachable" }]);
  render(<Infrastructure project={project} read={read} write={vi.fn()} />);
  expect(await screen.findByText("Last seen running")).toBeDefined();
  expect(screen.getAllByText("Docker is not reachable")).toHaveLength(1);
});
