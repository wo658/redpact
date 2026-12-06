import type { Environment, Project, Repo, Stack, StackInstance } from "../api/types";

// Mock projects. Like the runtime, a project's id is the id of the
// repository that owns its stack. Only shop-api has commits and worktrees.
export const mockRepos: Repo[] = [
  { id: "a1c4e9f02b7d", projectId: "a1c4e9f02b7d", name: "shop-api", path: "~/src/shop-api", base: "main" },
  { id: "5d0b8e13c6aa", projectId: "a1c4e9f02b7d", name: "billing-api", path: "~/src/billing-api", base: "main" },
  { id: "e72f19c4d830", projectId: "a1c4e9f02b7d", name: "web", path: "~/src/web", base: "main" },
  { id: "9b3a6d2e1f47", projectId: "9b3a6d2e1f47", name: "ledger", path: "~/src/ledger", base: "main" },
];

export const mockProjects: Project[] = [
  { id: "a1c4e9f02b7d", name: "Commerce", stackRepoId: "a1c4e9f02b7d", repoIds: ["a1c4e9f02b7d", "5d0b8e13c6aa", "e72f19c4d830"] },
  { id: "9b3a6d2e1f47", name: "Ledger", stackRepoId: "9b3a6d2e1f47", repoIds: ["9b3a6d2e1f47"] },
];

// Stacks in the shape GET /api/projects/<project>/stack answers. Commerce's
// postgres is starting for a run. Ledger shows Docker not answering, so its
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
        name: "app",
        kind: "app",
        repo: "shop-api",
        source: "base",
        state: "ready",
        detail: "",
        variants: [],
        uses: ["postgres", "redis"],
        instances: [inst("app", "co-3", "running")],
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

// What an agent drew for the Commerce project with `redpact project diagram`
// (decision 0022): one self-contained page, inline SVG and CSS, no script.
// Ledger has none yet.
const commerceArchitecture = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Commerce architecture</title>
<style>
html, body { height: 100%; }
body { margin: 0; background: #fff; color: #1f2328; font: 14px/1.4 -apple-system, "Segoe UI", Helvetica, Arial, sans-serif; }
main { box-sizing: border-box; min-height: 100%; display: flex; align-items: center; justify-content: center; padding: 24px 28px; overflow-x: auto; }
svg { display: block; width: 100%; max-width: 1040px; min-width: 740px; height: auto; }
.node { fill: #f6f8fa; stroke: #8c959f; stroke-width: 1.5; }
.repo { fill: #fff; stroke: #57606a; }
.app { fill: #ddf4ff; stroke: #0969da; }
.external { fill: #fff; stroke-dasharray: 6 4; }
.name { font-weight: 600; font-size: 15px; fill: #1f2328; }
.note, .heading { font-size: 13px; fill: #59636e; }
.uses { stroke: #6e7781; stroke-width: 1.5; fill: none; marker-end: url(#head); }
</style>
</head>
<body>
<main>
<svg viewBox="0 0 820 300" role="img" aria-label="Tests in billing-api use postgres. Tests in shop-api use postgres, redis and llm. Tests in web use the app of shop-api. The app, postgres and redis get a copy per worktree; llm is external and shared.">
<defs><marker id="head" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 0L10 5L0 10z" fill="#6e7781"/></marker></defs>
<text class="heading" x="20" y="16">Tests in</text>
<text class="heading" x="600" y="16">Services</text>
<rect class="node repo" x="20" y="40" width="150" height="44" rx="10"/><text class="name" x="36" y="68">billing-api</text>
<rect class="node repo" x="20" y="138" width="150" height="44" rx="10"/><text class="name" x="36" y="166">shop-api</text>
<rect class="node repo" x="20" y="236" width="150" height="44" rx="10"/><text class="name" x="36" y="264">web</text>
<rect class="node app" x="310" y="228" width="180" height="60" rx="10"/><text class="name" x="326" y="252">app</text><text class="note" x="326" y="272">shop-api · per worktree</text>
<rect class="node" x="600" y="32" width="200" height="60" rx="10"/><text class="name" x="616" y="56">postgres</text><text class="note" x="616" y="76">postgres:16 · per worktree</text>
<rect class="node" x="600" y="130" width="200" height="60" rx="10"/><text class="name" x="616" y="154">redis</text><text class="note" x="616" y="174">redis:7 · per worktree</text>
<rect class="node external" x="600" y="228" width="200" height="60" rx="10"/><text class="name" x="616" y="252">llm</text><text class="note" x="616" y="272">external · shared</text>
<path class="uses" d="M170 62 L598 62"/>
<path class="uses" d="M170 154 C380 154 420 72 598 72"/>
<path class="uses" d="M170 160 L598 160"/>
<path class="uses" d="M170 166 C530 166 520 248 598 248"/>
<path class="uses" d="M170 258 L308 258"/>
</svg>
</main>
</body>
</html>
`;

// Pages by project id. The mock has no runtime to serve them, so each
// diagram's url is the page itself as a data: URL, which a sandboxed frame
// opens the same way.
export const mockDiagramPages: Record<string, { page: string; updatedAt: string }> = {
  a1c4e9f02b7d: { page: commerceArchitecture, updatedAt: "2026-12-03T16:40:00Z" },
};

// The machine has every tool and a running Docker engine.
export const mockEnvironment: Environment = {
  ok: true,
  checkedAt: "2026-12-04T09:00:00Z",
  docker: { reachable: true, addr: "unix:///var/run/docker.sock", reason: "", fix: "" },
  checks: [
    { name: "git", kind: "git", level: "ok", version: "2.47.0" },
    { name: "docker", kind: "docker", level: "ok" },
    { name: "agent", kind: "agent", level: "ok", path: "/usr/local/bin/claude" },
  ],
  next: "",
};
