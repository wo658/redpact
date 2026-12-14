import { diagramUrl } from "../catalog/diagram-example";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { graph as exampleGraph, read as readCommit } from "../catalog/git-data";
import { screen } from "storybook/test";
import { App } from "../app";
import { rows, paths } from "../review-examples";
import type { Workspace } from "../navigation";

export const page = {
  component: App,
  parameters: { layout: "fullscreen", controls: { disable: true } },
  tags: ["!manifest"],
} satisfies Meta<typeof App>;
export type Story = StoryObj<typeof page>;
export type Context = Parameters<NonNullable<Story["play"]>>[0];
const projects: Workspace[] = ["Redpact", "Web console"].map((name, index) => ({
  id: String(index),
  name,
  repos: [{ id: String(index), known: true, name }],
}));
const graph = { ...exampleGraph, repoId: "0" };
const data: Record<string, unknown> = {
  projects,
  "reports/history": {
    id: "history",
    checkoutId: "history",
    state: "review",
    version: 3,
    versions: [
      { version: 2, submittedAt: "2026-12-09", summary: "Remember the selected run when switching branches." },
      { version: 3, submittedAt: "2026-12-10" },
    ],
    facts: {
      base: "main",
      commits: [graph.commits[0], graph.commits[2]],
      files: { changed: 8, insertions: 146, deletions: 32 },
      verdict: rows[0].verdict,
    },
    summary: {
      format: "text",
      text: "Keep the selected run after refresh\n\nThe run list now remembers the selected test run when you refresh the page. Switching branches shows the latest run for that worktree.\n\nIf a saved run is no longer available, the list opens the most recent run instead.",
    },
  },
  "checkouts/history/changes": {
    total: { changed: 8, insertions: 146, deletions: 32 },
    files: Array.from({ length: 8 }, (_, i) => ({
      path: paths[i],
      status: "modified",
      old: i === 0 ? ["function selectRun(runs, selected) {", "const run = runs[0]", "return run", "}"] : ["selectRun(runs)"],
      new:
        i === 0
          ? ["function selectRun(runs, selected) {", "const run = selected ?? runs[0]", "return run", "}"]
          : ["selectRun(runs, saved)"],
    })),
  },
  "agents/demo/output": [{ kind: "text", text: "The selected run is now saved per worktree. Refreshing the page restores it." }],
  "runs/demo": {
    status: "finished",
    verdict: rows[0].verdict,
    tests: [{ name: "Unit tests", status: "finished", result: "passed", command: "go test ./..." }],
  },
  "checkouts/history": { id: "history", projectId: "0", repoId: "0", report: rows[0].report, verdict: rows[0].verdict },
  "projects/0/stack": {
    projectId: "0",
    services: [
      { name: "api", kind: "app", state: "ready", uses: ["postgres"], instances: [{ state: "running" }], variants: [] },
      { name: "postgres", kind: "container", state: "ready", uses: [], instances: [{ state: "running" }], variants: [] },
    ],
  },
  "projects/0/inbox": { rows },
  "projects/1/inbox": { rows: [] },
  "repos/0/graph": graph,
  "repos/1/graph": { ...graph, commits: [], branches: [] },
  "repos/0/base": { repoId: "0", base: "main", chosen: false, branches: ["develop", "main", "origin/main"] },
  "repos/1/base": { repoId: "1", base: "main", chosen: false, branches: ["main"] },
  "repos/0/localValues": { names: ["DATABASE_URL", "PORT"] },
  "repos/0/tests": {
    tests: [
      { name: "Unit tests", command: "go test ./..." },
      { name: "Web", command: "npm run check" },
      { name: "Go vet", command: "go vet ./..." },
      { name: "Lint", command: "golangci-lint run" },
    ],
  },
  "repos/1/tests": { tests: [] },
};
export const demo: Story = {
  args: {
    read: async (path, signal) => {
      if (path.endsWith("/diagram")) {
        return { url: diagramUrl };
      }
      if (path.includes("/commits/")) {
        return readCommit(path, signal);
      }
      path = path.replace(/\?scope=unmerged$/, "");
      return path.startsWith("agents/") ? data["agents/demo/output"] : (data[path] ?? []);
    },
    write: async (path, body?: { branch?: string }) => {
      if (path.endsWith("/questions")) {
        return { id: crypto.randomUUID(), state: "exited", session: "demo" };
      }
      if (path.endsWith(":checkSettings")) {
        return {
          ok: true,
          state: "passed",
          tests: [{ name: "unit", result: "passed", command: "go test ./...", exitCode: 0, logTail: "" }],
        };
      }
      if (path.endsWith(":applySettings")) {
        return { ok: true };
      }
      if (path.endsWith(":deliver")) {
        return { state: "merged" };
      }
      if (path.endsWith("/base")) {
        return { repoId: "0", base: body?.branch ?? "main", chosen: !!body, branches: ["develop", "main", "origin/main"] };
      }
      if (path === "checkouts") {
        return { id: "history", projectId: "0", repoId: "0" };
      }
      return { id: "demo" };
    },
  },
};
async function openSidebar({ canvas, userEvent }: Context) {
  await canvas.findByRole("tab", { name: "Overview" });
  if (!canvas.queryByRole("button", { name: "Settings" })) {
    await userEvent.click(canvas.getByRole("button", { name: "Toggle sidebar" }));
  }
}

export async function navigate(ctx: Context, name: string) {
  await openSidebar(ctx);
  await ctx.userEvent.click(await screen.findByRole("button", { name }));
}
