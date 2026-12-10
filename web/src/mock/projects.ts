import type { Environment, Project, Repo, Stack, StackInstance } from "../api/types";
import commercePage from "./diagrams/commerce.html?raw";
import commerceUrl from "./diagrams/commerce.html?url";
import ledgerPage from "./diagrams/ledger.html?raw";
import ledgerUrl from "./diagrams/ledger.html?url";

// Mock projects. Like the runtime, a project's id is the id of the
// repository that owns its stack. Only shop-api has commits and worktrees.
export const mockRepos: Repo[] = [
  { id: "a1c4e9f02b7d", projectId: "a1c4e9f02b7d", name: "shop-api", path: "~/src/shop-api", base: "main" },
  { id: "5d0b8e13c6aa", projectId: "a1c4e9f02b7d", name: "billing-api", path: "~/src/billing-api", base: "main" },
  { id: "e72f19c4d830", projectId: "a1c4e9f02b7d", name: "web", path: "~/src/web", base: "main" },
  { id: "9b3a6d2e1f47", projectId: "9b3a6d2e1f47", name: "ledger", path: "~/src/ledger", base: "main" },
];

const project = (id: string, name: string, repoIds: string[]): Project => ({
  id,
  name,
  listed: repoIds.length > 1,
  stackRepoId: id,
  repoIds,
  repos: mockRepos.filter((r) => repoIds.includes(r.id)).map((r) => ({ id: r.id, name: r.name, path: r.path, known: true })),
});

export const mockProjects: Project[] = [
  project("a1c4e9f02b7d", "Commerce", ["a1c4e9f02b7d", "5d0b8e13c6aa", "e72f19c4d830"]),
  project("9b3a6d2e1f47", "Ledger", ["9b3a6d2e1f47"]),
];

// Stacks in the shape GET /api/v1/projects/<project>/stack answers. Commerce
// is three apps, each named for its repository: web calls shop-api, which
// calls billing-api. Commerce's postgres is starting for a run. Ledger shows Docker not answering, so its
// container service is down.
const at = "2026-12-02T09:00:00Z";
const inst = (service: string, checkoutId: string, state: StackInstance["state"]): StackInstance => ({
  service,
  checkoutId,
  worktree: `~/work/shop-api/.worktrees/${checkoutId}`,
  state,
  host: "127.0.0.1",
  startedAt: at,
});

export const mockStacks: Stack[] = [
  {
    projectId: "a1c4e9f02b7d",
    services: [
      {
        name: "web",
        kind: "app",
        repo: "web",
        source: "base",
        state: "ready",
        detail: "",
        variants: [],
        uses: ["shop-api"],
        instances: [],
      },
      {
        name: "shop-api",
        kind: "app",
        repo: "shop-api",
        source: "base",
        state: "ready",
        detail: "",
        variants: [],
        uses: ["postgres", "redis", "billing-api", "llm"],
        instances: [inst("shop-api", "co-3", "running")],
      },
      {
        name: "billing-api",
        kind: "app",
        repo: "billing-api",
        source: "base",
        state: "ready",
        detail: "",
        variants: [],
        uses: ["postgres"],
        instances: [inst("billing-api", "co-3", "running")],
      },
      {
        name: "llm",
        kind: "external",
        provider: "external",
        state: "ready",
        detail: "",
        variants: ["mock", "api"],
        uses: [],
        instances: [],
      },
      {
        name: "postgres",
        kind: "inline",
        provider: "container",
        image: "postgres:16",
        state: "starting",
        detail: "Starting for 1 worktree",
        variants: [],
        uses: [],
        instances: [inst("postgres", "co-3", "running"), inst("postgres", "co-5", "starting")],
      },
      {
        name: "redis",
        kind: "compose",
        repo: "shop-api",
        path: "docker-compose.yml",
        composeService: "redis",
        state: "ready",
        detail: "",
        variants: [],
        uses: [],
        instances: [inst("redis", "co-3", "running")],
      },
    ],
  },
  {
    projectId: "9b3a6d2e1f47",
    services: [
      {
        name: "mock-bank",
        kind: "inline",
        provider: "process",
        state: "ready",
        detail: "",
        variants: [],
        uses: [],
        instances: [],
      },
      {
        name: "postgres",
        kind: "inline",
        provider: "container",
        image: "postgres:16",
        state: "down",
        detail: "Docker is not reachable",
        variants: [],
        uses: [],
        instances: [],
      },
    ],
  },
];

// What an agent drew for each project with `redpact project diagram`: one
// self-contained page, inline SVG and CSS, no script. The app frames only
// its own origin's pages (frame-src 'self'), so each page is a file the
// app's server serves, as the runtime serves real ones, not a data: URL.
export const mockDiagramPages: Record<string, { page: string; url: string; updatedAt: string }> = {
  a1c4e9f02b7d: { page: commercePage, url: commerceUrl, updatedAt: "2026-12-03T16:40:00Z" },
  "9b3a6d2e1f47": { page: ledgerPage, url: ledgerUrl, updatedAt: "2026-12-04T10:15:00Z" },
};

// The machine has every tool and a running Docker engine.
export const mockEnvironment: Environment = {
  ok: true,
  checkedAt: "2026-12-04T09:00:00Z",
  runtime: { version: "dev", os: "darwin", arch: "arm64", pid: 4242, startedAt: "2026-12-04T08:55:00Z" },
  docker: { reachable: true, addr: "unix:///var/run/docker.sock", reason: "", fix: "" },
  checks: [
    { name: "git", kind: "git", level: "ok", version: "2.47.0" },
    { name: "docker", kind: "docker", level: "ok" },
    { name: "agent", kind: "agent", level: "ok", path: "/usr/local/bin/claude" },
  ],
  unset: [],
};
