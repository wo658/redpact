import type { Test } from "@/api/generated/evidence";
import type { FileChange } from "@/api/generated/git";
import { diagramUrl } from "./diagram-example";
import { graph as exampleGraph, read as readCommit } from "./git-data";
import { cacheChanges, forecastChanges, rows, signupChanges, total, vacancyChanges } from "./review-examples";
import { cacheReport, forecastReport, signupReport, vacancyReport } from "./sample-reports";
import type { Workspace } from "./navigation";
import type { Read, Write } from "./resource";

// Sample data for Storybook and the hosted demo on redpact.dev, which has no
// runtime behind it. It follows one Kotlin backend, a daycare waitlist, so
// every screen tells the same story.
const projects: Workspace[] = [
  { id: "0", name: "Daycare waitlist", repos: [{ id: "0", known: true, name: "waitlist-api" }] },
  { id: "1", name: "Parent app", repos: [{ id: "1", known: true, name: "parent-app" }] },
];
const sampleApp = { repoId: "0", repo: "/src/waitlist-api" };
const graph = { ...exampleGraph, repoId: "0" };
const commit = (sha: string) => graph.commits.find((c) => c.sha === sha)!;

const gradle = (name: string, task: string, durationMs: number): Test => ({
  name,
  command: "./gradlew " + task + " --console=plain",
  mode: "in-process",
  status: "finished",
  result: "passed",
  state: "healthy",
  exitCode: 0,
  durationMs,
});
const passing = [
  gradle("unit", "test", 9840),
  gradle("mysql", "mysqlSmoke", 21300),
  gradle("redis", "redisSmoke", 6120),
  gradle("kafka", "kafkaTest", 34800),
];
const mysqlFailure: Test = {
  ...passing[1],
  result: "failed",
  state: "new_failure",
  exitCode: 1,
  base: { result: "passed", exitCode: 0 },
  caseCounts: { passed: 5, failed: 1, skipped: 0 },
  cases: [
    {
      suite: "WaitlistMigrationTest",
      name: "keeps the earliest signup when a client retries",
      status: "failed",
      message: "expected: <1> but was: <0>",
    },
  ],
};
// Two minutes on: a run follows its commit and takes as long.
const later = (at: string) => new Date(Date.parse(at) + 120_000).toISOString();
const run = (id: string, checkoutId: string, tests: Test[], verdict: object, startedAt: string) => ({
  id,
  checkoutId,
  status: "finished",
  scope: "full",
  result: tests.some((t) => t.result === "failed") ? "failed" : "passed",
  startedAt,
  finishedAt: later(startedAt),
  verdict,
  tests,
});
const logs: Record<string, string> = {
  mysql: [
    "> Task :mysqlSmoke",
    "",
    "WaitlistMigrationTest > keeps the earliest signup when a client retries() FAILED",
    "    org.opentest4j.AssertionFailedError: expected: <1> but was: <0>",
    "        at WaitlistMigrationTest.kt:41",
    "",
    "6 tests completed, 1 failed",
    "",
    "> Task :mysqlSmoke FAILED",
    "BUILD FAILED in 21s",
  ].join("\n"),
};

const rowOf = (id: string) => rows.find((row) => row.checkoutId === id)!;
const remote = "git@github.com:acme/waitlist.git";
// What a worktree with a report answers: the report, its diff and its full run.
// shas are newest first; the last version came in on the day its row says.
const submitted = (id: string, version: number, shas: string[], changes: FileChange[], text: string, tests = passing) => {
  const { branch, report, verdict } = rowOf(id);
  const day = Date.parse(report!.submittedAt);
  return {
    ["reports/" + id]: {
      id,
      checkoutId: id,
      state: report!.state,
      version,
      versions: Array.from({ length: version }, (_, i) => ({
        version: i + 1,
        submittedAt: new Date(day - (version - 1 - i) * 86_400_000).toISOString().slice(0, 10),
      })),
      facts: { base: "main", branch, commits: shas.map(commit), files: total(changes), verdict, runId: "run-" + id },
      summary: { format: "html", text },
    },
    ["checkouts/" + id + "/changes"]: { total: total(changes), files: changes },
    ["checkouts/" + id + "/deliveryOptions"]: { how: "merge", pr: { available: true, reason: "", remote } },
    ["runs/run-" + id]: run("run-" + id, id, tests, verdict!, later(commit(shas[0]).at)),
  };
};
const expiry = submitted("expiry", 1, ["e2a9f47"], cacheChanges, cacheReport);

const draftCommit = { sha: "a13f0d9", message: "Work in progress", author: "Mina Cho", at: "2026-12-15T11:20:00Z", verdict: null };
// Work nobody submitted a report for still answers with its facts.
function draft(id: string) {
  const row = rows.find((r) => r.checkoutId === id);
  const facts = {
    base: "main",
    branch: row?.branch ?? "",
    head: "4f1c2ab98d0e7c6b5a4938271605f4e3d2c1b0a9",
    ahead: 1,
    commits: [draftCommit],
    files: { changed: 1, insertions: 12, deletions: 3 },
    verdict: row?.verdict ?? null,
  };
  return { id, checkoutId: id, state: "draft", version: 0, summary: null, versions: [], changeRequests: [], facts };
}

const data: Record<string, unknown> = {
  projects,
  ...submitted("vacancy", 2, ["4f9c2e1", "b7d03a8"], vacancyChanges, vacancyReport),
  ...submitted("signup", 1, ["c81e5d2"], signupChanges, signupReport, [passing[0], mysqlFailure, ...passing.slice(2)]),
  ...submitted("forecast", 1, ["5e7a1c4", "9d02f6b"], forecastChanges, forecastReport),
  ...expiry,
  "reports/expiry": {
    ...expiry["reports/expiry"],
    delivery: { state: "pr_open", how: "pr", url: "https://github.com/acme/waitlist/pull/41" },
  },
  // What "Run all tests" starts: the same tests, passing again.
  "runs/demo": run("demo", "vacancy", passing, rowOf("vacancy").verdict!, "2026-12-15T10:44:00Z"),
  "agents/demo/output": [
    {
      kind: "text",
      text: "Every notice goes out in join order before the request waits for an ack. The cached seat count is cleared right after, so the status page reads fresh numbers.",
    },
  ],
  "projects/0/stack": {
    projectId: "0",
    services: [
      {
        name: "waitlist-api",
        kind: "app",
        repo: "waitlist-api",
        repoId: "0",
        state: "ready",
        uses: ["mysql", "redis", "kafka"],
        instances: [{ state: "running" }],
        variants: [],
      },
      {
        name: "mysql",
        kind: "inline",
        provider: "container",
        image: "mysql:8.4",
        state: "ready",
        uses: [],
        instances: [{ state: "running" }],
        variants: [],
      },
      {
        name: "redis",
        kind: "inline",
        provider: "container",
        image: "redis:7",
        state: "ready",
        uses: [],
        instances: [{ state: "running" }],
        variants: [],
      },
      {
        name: "kafka",
        kind: "inline",
        provider: "container",
        image: "apache/kafka:4.1.0",
        state: "ready",
        uses: [],
        instances: [{ state: "running" }],
        variants: [],
      },
    ],
  },
  "projects/0/inbox": { rows },
  "projects/1/inbox": { rows: [] },
  "repos/0/graph": graph,
  "repos/1/graph": { ...graph, commits: [], branches: [] },
  "repos/0/baseApp": { ok: true, app: { ...sampleApp, state: "stopped" } },
  "repos/0/localValues": { ok: true, repo: "/work/web", names: ["LLM_API_KEY"], hints: { LLM_API_KEY: "wxyz" } },
  "repos/0/localValues/LLM_API_KEY": { ok: true, name: "LLM_API_KEY", value: "sample-key-0123456789-wxyz" },
  "repos/0/base": { repoId: "0", base: "main", chosen: false, branches: ["main", "release"] },
  "repos/1/base": { repoId: "1", base: "main", chosen: false, branches: ["main"] },
  "repos/0/tests": { tests: passing.map(({ name, command }) => ({ name, command })) },
  "repos/1/tests": { tests: [] },
  "runtime/update": { current: "0.9.0", latest: "0.9.0", available: false, fromSource: false, updating: false },
  environment: {
    ok: true,
    checkedAt: "2026-12-17T09:00:00Z",
    runtime: { version: "0.9.0", os: "darwin", arch: "arm64", pid: 4242, startedAt: "2026-12-17T08:00:00Z" },
    docker: { reachable: true, addr: "unix:///var/run/docker.sock", reason: "", fix: "" },
    checks: [
      { name: "git", kind: "git", level: "ok", version: "2.47.1" },
      { name: "docker", kind: "docker", level: "ok", version: "28.0.1" },
      { name: "claude", kind: "agent", level: "ok", version: "2.1.0" },
    ],
    unset: [],
  },
  machineSettings: { port: 23357, portFixed: false, secrets: [], report: { language: "en", format: "html" }, delivery: { how: "merge" } },
  agentSignIn: { harness: "claude", way: "login", tokenStored: false },
  agentLimits: {
    harness: "claude",
    timeoutMinutes: 30,
    unreadable: ["~/.ssh", "~/.aws"],
    dataFolderUnreadable: true,
    roles: [
      { role: "ask", writes: "nothing", tools: ["Read", "Grep", "Glob"], denied: ["WebFetch"], network: "none" },
      { role: "merge", writes: "worktree", tools: ["Read", "Edit", "Bash(./gradlew test)"], denied: ["WebFetch"], network: "none" },
    ],
  },
  "skills?project=0": {
    agents: [{ target: "claude", places: [{ scope: "user", state: "installed", install: "claude plugin install redpact@redpact" }] }],
  },
};
for (const row of rows) {
  const ran = data["runs/run-" + row.checkoutId] !== undefined;
  data["checkouts/" + row.checkoutId] = {
    id: row.checkoutId,
    projectId: "0",
    repoId: "0",
    repo: row.repo,
    branch: row.branch,
    report: row.report,
    verdict: row.verdict,
    lastRunId: ran ? "run-" + row.checkoutId : null,
    lastFullRunId: ran ? "run-" + row.checkoutId : null,
  };
  data["checkouts/" + row.checkoutId + "/app"] = {
    ok: true,
    app: ran ? { declared: true, state: "running", url: "http://127.0.0.1:55110" } : { declared: true, state: "stopped" },
  };
  // The session services a kept workspace leaves beside the worktree: up
  // after a recent run, stopped once idle.
  data["checkouts/" + row.checkoutId + "/status"] = ran
    ? { ok: true, services: { mysql: { 3306: "127.0.0.1:55101" }, redis: { 6379: "127.0.0.1:55102" } } }
    : { ok: true, stoppedServices: ["mysql", "redis"] };
}

export const sampleRead: Read = async (path, signal) => {
  if (path.endsWith("/diagram")) {
    return { url: diagramUrl };
  }
  if (path.includes("/commits/")) {
    return readCommit(path, signal);
  }
  if (path.includes("/logs/")) {
    return logs[decodeURIComponent(path.split("/logs/")[1])] ?? "BUILD SUCCESSFUL";
  }
  if (/^reports\/[^/]+$/.test(path) && !data[path]) {
    return draft(path.slice("reports/".length));
  }
  return path.startsWith("agents/") ? data["agents/demo/output"] : (data[path] ?? []);
};

function sampleServices(on: boolean) {
  return on
    ? { services: { mysql: { 3306: "127.0.0.1:55201" }, redis: { 6379: "127.0.0.1:55202" } } }
    : { stoppedServices: ["mysql", "redis"] };
}

export const sampleWrite: Write = async (path, body) => {
  if (/\/app:(start|stop)$/.test(path)) {
    const app = path.endsWith("start")
      ? { declared: true, state: "running", url: "http://127.0.0.1:55110" }
      : { declared: true, state: "stopped" };
    data[path.replace(/:(start|stop)$/, "")] = { ok: true, app };
    // The app's services go on and off with it.
    data[path.replace(/\/app:(start|stop)$/, "/status")] = { ok: true, ...sampleServices(path.endsWith("start")) };
    return { ok: true, app };
  }
  if (/\/services:(start|stop)$/.test(path)) {
    const services = sampleServices(path.endsWith("start"));
    data[path.replace(/\/services:(start|stop)$/, "/status")] = { ok: true, ...services };
    return services;
  }
  if (path.startsWith("repos/0/baseApp:")) {
    const app = path.endsWith(":start")
      ? { ...sampleApp, state: "running", branch: "main", commit: "b7d03a8c41", url: "http://127.0.0.1:55300" }
      : { ...sampleApp, state: "stopped" };
    data["repos/0/baseApp"] = { ok: true, app };
    return { ok: true, app };
  }
  if (path.endsWith("/questions")) {
    return { id: crypto.randomUUID(), state: "exited", session: "demo" };
  }
  if (path.endsWith(":checkSettings")) {
    return {
      ok: true,
      state: "passed",
      tests: [{ name: "unit", result: "passed", command: "./gradlew test --console=plain", exitCode: 0, logTail: "" }],
    };
  }
  if (path.endsWith(":applySettings")) {
    return { ok: true };
  }
  if (path === "runtime/update:check" || path === "runtime:update") {
    return data["runtime/update"];
  }
  if (path === "agentSignIn/harness") {
    const harness = (body as { harness?: string } | undefined)?.harness ?? "claude";
    return { harness, way: "login", tokenStored: false };
  }
  if (path.startsWith("agentSignIn")) {
    return { harness: "claude", way: "login", tokenStored: false, status: "canceled", wantsCode: false };
  }
  if (path.includes("/localValues/")) {
    return data["repos/0/localValues"];
  }
  if (path.endsWith(":deliver")) {
    return { state: "merged" };
  }
  if (path === "checkouts") {
    return { id: "vacancy", projectId: "0", repoId: "0" };
  }
  return { id: "demo" };
};
