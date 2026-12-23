import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { composeStories } from "@storybook/react-vite";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import * as stories from "./pages/worktree.stories";
import { findEnabledButton } from "./enabled-button";
import { ProjectSettings } from "./project-tools";
import { SetupEditor } from "./setup-editor";
import { ChatPanel } from "./chat-panel";
import { rows } from "./review-examples";

const { Overview: Dashboard } = composeStories(stories);
const project = { id: "a/b", name: "Redpact", repos: [{ id: "r/1", name: "web", known: true }] };

beforeEach(() => {
  vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function reader(answers: Record<string, unknown>) {
  return vi.fn(async (path: string) => {
    if (path in answers) {
      return answers[path];
    }
    throw new Error("unexpected " + path);
  });
}

const machine = {
  runtime: { version: "0.9.0" },
  "runtime/update": { current: "0.9.0", latest: "0.9.1", available: true, fromSource: false, updating: false },
  environment: {
    ok: false,
    checkedAt: "2026-12-17T00:00:00Z",
    runtime: { version: "0.9.0", os: "darwin", arch: "arm64", pid: 1, startedAt: "2026-12-17T00:00:00Z" },
    docker: { reachable: false, addr: "", reason: "no engine answered", fix: "Start Docker Desktop" },
    checks: [
      { name: "git", kind: "git", level: "ok", version: "2.47" },
      { name: "gh", kind: "tool", level: "warning", install: "brew install gh" },
    ],
    unset: [],
  },
  machineSettings: {
    port: 23357,
    portFixed: false,
    secrets: ["GITHUB_TOKEN"],
    report: { language: "ko", format: "html" },
    delivery: { how: "pr" },
  },
};

it("checks for and installs a Redpact update from Settings", async () => {
  const write = vi.fn(async (path: string) => ({
    current: "0.9.0",
    latest: "0.9.1",
    available: true,
    fromSource: false,
    updating: path === "runtime:update",
  }));
  render(<ProjectSettings project={project} read={reader(machine)} write={write} dark={false} onDark={vi.fn()} />);
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Machine" }));
  expect(await screen.findByText("0.9.1 available")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Check for updates" }));
  expect(write).toHaveBeenCalledWith("runtime/update:check", {});
  fireEvent.click(await screen.findByRole("button", { name: "Install 0.9.1" }));
  expect(write).toHaveBeenLastCalledWith("runtime:update", {});
  expect(await screen.findByText(/restarts on 0.9.1/)).toBeDefined();
});

it("says a build from source is not updated from Settings", async () => {
  const read = reader({ ...machine, "runtime/update": { current: "dev", available: false, fromSource: true, updating: false } });
  render(<ProjectSettings project={project} read={read} write={vi.fn()} dark={false} onDark={vi.fn()} />);
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Machine" }));
  expect(await screen.findByText(/built from source/)).toBeDefined();
  expect(screen.queryByRole("button", { name: "Check for updates" })).toBeNull();
});

it("shows the machine check and config without running install lines", async () => {
  render(<ProjectSettings project={project} read={reader(machine)} write={vi.fn()} dark={false} onDark={vi.fn()} />);
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Machine" }));
  expect(await screen.findByText("Start Docker Desktop")).toBeDefined();
  expect(screen.getByText("brew install gh")).toBeDefined();
  expect(screen.getByText("23357")).toBeDefined();
  expect(screen.getByText("GITHUB_TOKEN")).toBeDefined();
  expect(screen.getByText("Pull request")).toBeDefined();
});

const agents = {
  agentSignIn: { way: "token", tokenStored: true },
  agentLimits: {
    harness: "claude",
    timeoutMinutes: 30,
    unreadable: ["~/.ssh"],
    dataFolderUnreadable: true,
    roles: [{ role: "review", writes: "nothing", tools: ["Read"], denied: ["Bash"], network: "none" }],
  },
  "skills?project=a%2Fb": {
    agents: [{ target: "claude", places: [{ scope: "user", state: "not_installed", install: "claude plugin install redpact@redpact" }] }],
  },
};

it("shows how agents sign in and removes the stored token", async () => {
  const write = vi.fn(async () => ({ way: "login", tokenStored: false }));
  render(<ProjectSettings project={project} read={reader(agents)} write={write} dark={false} onDark={vi.fn()} />);
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Agents" }));
  expect(await screen.findByText("Setup token stored")).toBeDefined();
  expect(screen.getByText("30 minutes")).toBeDefined();
  expect(screen.getByText("~/.ssh")).toBeDefined();
  expect(screen.getByText("claude plugin install redpact@redpact")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Remove token" }));
  expect(write).toHaveBeenCalledWith("agentSignIn/token");
  expect(await screen.findByText("Claude Code login")).toBeDefined();
});

it("stores a pasted setup token with PUT and never shows it again", async () => {
  const write = vi.fn(async () => ({ way: "token", tokenStored: true }));
  render(
    <ProjectSettings
      project={project}
      read={reader({ ...agents, agentSignIn: { way: "login", tokenStored: false } })}
      write={write}
      dark={false}
      onDark={vi.fn()}
    />,
  );
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Agents" }));
  fireEvent.change(await screen.findByLabelText("Setup token"), { target: { value: "sk-secret" } });
  fireEvent.click(screen.getByRole("button", { name: "Store token" }));
  expect(write).toHaveBeenCalledWith("agentSignIn/token", { token: "sk-secret" }, "PUT");
  expect(await screen.findByText("Setup token stored")).toBeDefined();
  expect(screen.queryByDisplayValue("sk-secret")).toBeNull();
});

it("signs agents in from the browser with the code from the sign-in page", async () => {
  const read = reader({
    ...agents,
    agentSignIn: { way: "login", tokenStored: false },
    "agentSignIn/login": { status: "open", url: "https://claude.ai/oauth", wantsCode: true },
  });
  const write = vi.fn(async (path: string) =>
    path.endsWith(":submitCode") ? { status: "done", wantsCode: false } : { status: "starting", wantsCode: false },
  );
  render(<ProjectSettings project={project} read={read} write={write} dark={false} onDark={vi.fn()} />);
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Agents" }));
  fireEvent.click(await screen.findByRole("button", { name: "Sign in with Claude" }));
  expect(write).toHaveBeenCalledWith("agentSignIn/login", {});
  const link = await screen.findByRole("link", { name: "Open the sign-in page" });
  expect(link.getAttribute("href")).toBe("https://claude.ai/oauth");
  fireEvent.change(screen.getByLabelText("Code from the sign-in page"), { target: { value: "abc" } });
  fireEvent.click(screen.getByRole("button", { name: "Submit code" }));
  expect(write).toHaveBeenCalledWith("agentSignIn/login:submitCode", { code: "abc" });
});

it("sets and removes a repository's local values", async () => {
  const read = vi.fn(async (path: string) =>
    path.endsWith("/tests") ? { found: true, valid: true, tests: [] } : { names: ["DB_USER"], hints: { DB_USER: "" } },
  );
  const write = vi.fn(async () => ({ ok: true, names: ["API_KEY", "DB_USER"], hints: { API_KEY: "", DB_USER: "" } }));
  render(<ProjectSettings project={project} read={read} write={write} dark={false} onDark={vi.fn()} />);
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Environment" }));
  await screen.findByText("DB_USER");
  fireEvent.change(screen.getByLabelText("Name"), { target: { value: "API_KEY" } });
  fireEvent.change(screen.getByLabelText("Value"), { target: { value: "s3cret" } });
  fireEvent.click(screen.getByRole("button", { name: "Set value" }));
  expect(write).toHaveBeenCalledWith("repos/r%2F1/localValues/API_KEY", { value: "s3cret" }, "PATCH");
  expect(await screen.findByText("API_KEY")).toBeDefined();
  expect(screen.queryByDisplayValue("s3cret")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Remove DB_USER" }));
  expect(write).toHaveBeenLastCalledWith("repos/r%2F1/localValues/DB_USER");
});

it("keeps a text size for the whole page", async () => {
  render(<ProjectSettings project={project} read={reader({})} dark={false} onDark={vi.fn()} />);
  fireEvent.click(screen.getByRole("radio", { name: "Large" }));
  expect(document.documentElement.style.fontSize).toBe("17px");
  fireEvent.click(screen.getByRole("radio", { name: "Default" }));
  expect(document.documentElement.style.fontSize).toBe("");
});

it("asks the setup agent about a worktree's tests", async () => {
  const write = vi.fn(async () => ({ id: "ag-1", state: "exited", session: "s", checkoutId: "x" }));
  const read = vi.fn(async () => [{ kind: "text", text: "Use ./gradlew test" }]);
  render(<SetupEditor trees={[rows[0]]} read={read} write={write} onApplied={vi.fn()} />);
  fireEvent.click(screen.getByText("Set up tests"));
  fireEvent.change(screen.getByLabelText("Ask the setup agent"), { target: { value: "Which tests?" } });
  fireEvent.click(screen.getByRole("button", { name: "Ask" }));
  expect(write).toHaveBeenCalledWith("checkouts/" + encodeURIComponent(rows[0].checkoutId) + "/setupQuestions", {
    message: "Which tests?",
    session: "",
  });
  expect(await screen.findByText("Use ./gradlew test")).toBeDefined();
});

it("stops an agent that is still answering", async () => {
  const record = { id: "ag 1", state: "running", session: "s", checkoutId: "c" };
  const write = vi.fn(async (path: string) => (path.endsWith("/questions") ? record : {}));
  const read = vi.fn(async (path: string) => (path.startsWith("agents?") ? [record] : []));
  render(<ChatPanel read={read} write={write} path="checkouts/c" onClose={vi.fn()} onSent={vi.fn()} />);
  fireEvent.change(screen.getByLabelText("Message"), { target: { value: "Why?" } });
  fireEvent.click(screen.getByRole("button", { name: "Send message" }));
  fireEvent.click(await screen.findByRole("button", { name: "Stop agent" }));
  expect(write).toHaveBeenLastCalledWith("agents/ag%201:stop", {});
});

it("runs all tests again with the runtime's environment", async () => {
  const write = vi.fn(async () => ({ id: "demo" }));
  render(<Dashboard write={write} />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  fireEvent.keyDown(screen.getByRole("button", { name: "More actions" }), { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Run all tests" }));
  expect(write).toHaveBeenCalledWith("checkouts/vacancy:retest", {});
});

it("sends a change request on the report", async () => {
  const write = vi.fn(async () => ({}));
  render(<Dashboard write={write} />);
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  await screen.findByText(/Work report · v2/);
  fireEvent.keyDown(screen.getByRole("button", { name: "More actions" }), { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Request changes" }));
  fireEvent.change(await screen.findByLabelText("What should change"), { target: { value: "Add a test for full classes" } });
  fireEvent.click(screen.getByRole("button", { name: "Send request" }));
  expect(write).toHaveBeenCalledWith("reports/vacancy/changeRequests", { body: "Add a test for full classes" });
  await waitFor(() => expect(screen.queryByLabelText("What should change")).toBeNull());
});

it("asks Redpact to resolve merge conflicts", async () => {
  const write = vi.fn(async () => ({ state: "queued", how: "merge" }));
  const read = Dashboard.args.read!;
  const delivery = { state: "failed", how: "merge", into: "main", reason: "conflict", conflicts: ["Waitlist.kt"] };
  render(
    <Dashboard
      write={write}
      read={async (path, signal) => {
        const value = await read(path, signal);
        return path === "reports/vacancy" ? { ...(value as object), state: "merge_failed", delivery } : value;
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  fireEvent.click(await screen.findByRole("button", { name: "Resolve conflicts" }));
  expect(write).toHaveBeenCalledWith("checkouts/vacancy:fix", {});
});

it("shows a resolution to read and opens the pull request it was asked for", async () => {
  const write = vi.fn(async () => ({ state: "queued", how: "pr" }));
  const read = Dashboard.args.read!;
  const commit = "4f1c2ab98d0e7c6b5a4938271605f4e3d2c1b0a9";
  const delivery = { state: "resolved", how: "pr", into: "main", commit, conflicts: ["Waitlist.kt"] };
  const resolutions = [{ version: 2, into: "origin/main", commit, conflicts: ["Waitlist.kt"], at: "2026-12-22T10:00:00Z" }];
  const file = { path: "Waitlist.kt", status: "modified", old: ["<<<<<<< ours", "a", "=======", "b", ">>>>>>> theirs"], new: ["both"] };
  render(
    <Dashboard
      write={write}
      read={async (path, signal) => {
        if (path === "repos/0/commits/" + commit + "/resolution") {
          return { files: [file], truncated: false };
        }
        const value = await read(path, signal);
        return path === "reports/vacancy" ? { ...(value as object), state: "review", delivery, resolutions } : value;
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "feat/vacancy-alerts" }));
  const section = await screen.findByRole("region", { name: "Conflicts resolved with origin/main" });
  await waitFor(() => expect(section.textContent).toContain("both"));
  expect(section.textContent).toContain("<<<<<<< ours");
  expect(screen.getByRole("status").textContent).toContain("Review resolution");
  fireEvent.click(await findEnabledButton("Open pull request"));
  expect(write).toHaveBeenCalledWith("checkouts/vacancy:deliver", expect.objectContaining({ version: 2, how: "pr", into: "main" }));
});

it("shows an available update in the sidebar and opens it in Settings", async () => {
  const read = Dashboard.args.read!;
  render(
    <Dashboard
      read={async (path, signal) =>
        path === "runtime/update"
          ? { current: "0.9.0", latest: "0.9.1", available: true, fromSource: false, updating: false }
          : read(path, signal)
      }
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Update available" }));
  expect(screen.getByRole("tab", { name: "Machine", selected: true })).toBeDefined();
  expect(await screen.findByRole("button", { name: "Install 0.9.1" })).toBeDefined();
});
