import { afterEach, describe, expect, it, vi } from "vitest";
import { createHttpClient, type Client } from "./client";

// The HTTP client must call the routes the runtime serves
// (internal/api on main).
describe("http client", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const cases: { name: string; call: (c: Client) => Promise<unknown>; method: string; path: string; body?: unknown }[] = [
    { name: "repo graph", call: (c) => c.getRepoGraph("r1"), method: "GET", path: "/api/v1/repos/r1/graph" },
    { name: "work board", call: (c) => c.getWork("r1"), method: "GET", path: "/api/v1/repos/r1/work" },
    { name: "commit changes", call: (c) => c.getCommitChanges("r1", "abc"), method: "GET", path: "/api/v1/repos/r1/commits/abc/changes" },
    { name: "commit tree", call: (c) => c.getTree("r1", "abc"), method: "GET", path: "/api/v1/repos/r1/commits/abc/tree" },
    {
      name: "file at a commit",
      call: (c) => c.getFile("r1", "abc", "src/a b.ts"),
      method: "GET",
      path: "/api/v1/repos/r1/commits/abc/files/src/a%20b.ts",
    },
    { name: "worktree changes", call: (c) => c.getCommitChanges("r1", "wip:co-1"), method: "GET", path: "/api/v1/checkouts/co-1/changes" },
    { name: "worktree tree", call: (c) => c.getTree("r1", "wip:co-1"), method: "GET", path: "/api/v1/checkouts/co-1/tree" },
    {
      name: "file in a worktree",
      call: (c) => c.getFile("r1", "wip:co-1", "src/a b.ts"),
      method: "GET",
      path: "/api/v1/checkouts/co-1/files/src/a%20b.ts",
    },
    { name: "declared tests", call: (c) => c.getTests("r1"), method: "GET", path: "/api/v1/repos/r1/tests" },
    { name: "reveal", call: (c) => c.reveal("co-1"), method: "POST", path: "/api/v1/checkouts/co-1:reveal" },
    { name: "checkout", call: (c) => c.getCheckout("co-1"), method: "GET", path: "/api/v1/checkouts/co-1" },
    { name: "run", call: (c) => c.getRun("run-1"), method: "GET", path: "/api/v1/runs/run-1" },
    { name: "retest", call: (c) => c.retest("co-1"), method: "POST", path: "/api/v1/checkouts/co-1:retest" },
    { name: "report", call: (c) => c.getReport("co-1"), method: "GET", path: "/api/v1/reports/co-1" },
    {
      name: "change request",
      call: (c) => c.requestChanges("co-1", "Add a test."),
      method: "POST",
      path: "/api/v1/reports/co-1/changeRequests",
      body: { body: "Add a test." },
    },
    {
      name: "change request built from failed cases",
      call: (c) => c.requestChanges("co-1", "", { run: "run-1", test: "api", cases: [0, 2] }),
      method: "POST",
      path: "/api/v1/reports/co-1/changeRequests",
      body: { body: "", failures: { run: "run-1", test: "api", cases: [0, 2] } },
    },
    {
      name: "delivery",
      call: (c) => c.deliver("co-1", 2, "merge", "main"),
      method: "POST",
      path: "/api/v1/checkouts/co-1:deliver",
      body: { version: 2, how: "merge", into: "main", autoResolve: true },
    },
    {
      name: "delivery that stops on a conflict",
      call: (c) => c.deliver("co-1", 1, "merge", "release", false),
      method: "POST",
      path: "/api/v1/checkouts/co-1:deliver",
      body: { version: 1, how: "merge", into: "release", autoResolve: false },
    },
    { name: "merge agent", call: (c) => c.spawnFix("co-1"), method: "POST", path: "/api/v1/checkouts/co-1:fix" },
    { name: "health", call: (c) => c.getHealth(), method: "GET", path: "/api/v1/runtime" },
    { name: "inbox", call: (c) => c.getInbox("p1"), method: "GET", path: "/api/v1/projects/p1/inbox" },
    { name: "skills", call: (c) => c.listSkills("p 1"), method: "GET", path: "/api/v1/skills?project=p%201" },
    { name: "skills without a project", call: (c) => c.listSkills(), method: "GET", path: "/api/v1/skills" },
    {
      name: "skill install",
      call: (c) => c.installSkill({ target: "claude", scope: "repo", repo: "r1" }),
      method: "POST",
      path: "/api/v1/skills:install",
      body: { target: "claude", scope: "repo", repo: "r1" },
    },
    { name: "agent sign-in", call: (c) => c.getAgentSignIn(), method: "GET", path: "/api/v1/agentSignIn" },
    {
      name: "setup token",
      call: (c) => c.storeAgentToken("sk-ant-oat01-t"),
      method: "PUT",
      path: "/api/v1/agentSignIn/token",
      body: { token: "sk-ant-oat01-t" },
    },
    { name: "token removal", call: (c) => c.clearAgentToken(), method: "DELETE", path: "/api/v1/agentSignIn/token" },
    { name: "agent limits", call: (c) => c.getAgentLimits(), method: "GET", path: "/api/v1/agentLimits" },
    { name: "sign-in check", call: (c) => c.checkAgentSignIn(), method: "GET", path: "/api/v1/agentSignIn:check" },
    {
      name: "login code",
      call: (c) => c.submitAgentLoginCode("123"),
      method: "POST",
      path: "/api/v1/agentSignIn/login:submitCode",
      body: { code: "123" },
    },
    { name: "agent stop", call: (c) => c.stopAgent("a 1"), method: "POST", path: "/api/v1/agents/a%201:stop" },
    { name: "update state", call: (c) => c.getUpdate(), method: "GET", path: "/api/v1/runtime/update" },
    { name: "update install", call: (c) => c.applyUpdate(), method: "POST", path: "/api/v1/runtime:update" },
    { name: "machine settings", call: (c) => c.getMachine(), method: "GET", path: "/api/v1/machineSettings" },
    { name: "local values", call: (c) => c.getLocalValues("r1"), method: "GET", path: "/api/v1/repos/r1/localValues" },
    { name: "delivery options", call: (c) => c.getDeliveryOptions("co-1"), method: "GET", path: "/api/v1/checkouts/co-1/deliveryOptions" },
    {
      name: "settings check",
      call: (c) => c.checkSetup("co-1", "{}"),
      method: "POST",
      path: "/api/v1/checkouts/co-1:checkSettings",
      body: { settings: "{}" },
    },
    {
      name: "settings write",
      call: (c) => c.applySetup("co-1", "{}", false, true),
      method: "POST",
      path: "/api/v1/checkouts/co-1:applySettings",
      body: { settings: "{}", acceptFailed: false, replace: true },
    },
    {
      name: "setup question",
      call: (c) => c.askSetup("co-1", "why?"),
      method: "POST",
      path: "/api/v1/checkouts/co-1/setupQuestions",
      body: { message: "why?" },
    },
    { name: "architecture diagram", call: (c) => c.getDiagram("my project"), method: "GET", path: "/api/v1/projects/my%20project/diagram" },
  ];

  for (const tc of cases) {
    it(`calls ${tc.method} ${tc.path} for the ${tc.name}`, async () => {
      const fetch = vi.fn(async () => new Response("{}", { status: 200 }));
      vi.stubGlobal("fetch", fetch);
      await tc.call(createHttpClient());
      expect(fetch).toHaveBeenCalledOnce();
      const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
      expect(url).toBe(tc.path);
      expect(init.method).toBe(tc.method);
      if (tc.body !== undefined) {
        expect(JSON.parse(init.body as string)).toEqual(tc.body);
      }
    });
  }

  it("answers a report with its lists filled in, whatever the runtime left out", async () => {
    const wire = { id: "co-1", checkoutId: "co-1", version: 0, state: "draft", facts: { branch: "feature", commits: null } };
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify(wire), { status: 200 })),
    );
    const r = await createHttpClient().getReport("co-1");
    expect(r.summary).toBeNull();
    expect(r.changeRequests).toEqual([]);
    expect(r.delivery.state).toBe("none");
    expect(r.facts.commits).toEqual([]);
    expect(r.facts.newFailures).toEqual([]);
    expect(r.facts.conflicts).toEqual([]);
    expect(r.facts.verdict).toBeNull();
  });

  it("answers a delivery with every field, whatever the runtime left out", async () => {
    const answer = (wire: unknown) =>
      vi.stubGlobal(
        "fetch",
        vi.fn(async () => new Response(JSON.stringify(wire), { status: 202 })),
      );
    answer({ state: "queued", how: "merge", into: "main", head: "abc", conflicts: null });
    expect(await createHttpClient().deliver("co-1", 1, "merge", "main")).toEqual({
      state: "queued",
      how: "merge",
      into: "main",
      head: "abc",
      commit: "",
      runId: "",
      reason: "",
      detail: "",
      conflicts: [],
      agentId: "",
      url: "",
      at: "",
    });
    answer({ state: "resolving", conflicts: ["a.go"], agentId: "agent-1" });
    expect(await createHttpClient().spawnFix("co-1")).toMatchObject({
      state: "resolving",
      conflicts: ["a.go"],
      agentId: "agent-1",
      reason: "",
    });
    // The work board's items carry the delivery; one without it was not asked for.
    answer({
      repo: "shop",
      base: "main",
      items: [{ checkoutId: "co-1", delivery: { state: "none" } }, { checkoutId: "co-2" }],
    });
    const board = await createHttpClient().getWork("r1");
    expect(board.items.map((w) => w.delivery.state)).toEqual(["none", "none"]);
    expect(board.items[1].delivery.conflicts).toEqual([]);
  });

  it("answers an inbox with its lists and deliveries filled in", async () => {
    const wire = { projectId: "p1", counts: { blocked: 1 }, rows: [{ checkoutId: "co-1", reasons: null }], warnings: null };
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify(wire), { status: 200 })),
    );
    const inbox = await createHttpClient().getInbox("p1");
    expect(inbox.warnings).toEqual([]);
    expect(inbox.counts).toEqual({ needs_you: 0, blocked: 1, in_progress: 0, unsubmitted: 0, idle: 0, done: 0 });
    expect(inbox.rows[0].reasons).toEqual([]);
    expect(inbox.rows[0].run).toBeNull();
    expect(inbox.rows[0].files).toEqual([]);
    expect(inbox.rows[0].delivery.state).toBe("none");
  });

  it("throws the runtime's error code when a delivery is refused", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify({ error: { code: "version_mismatch" } }), { status: 409 })),
    );
    await expect(createHttpClient().deliver("co-1", 1, "merge", "main")).rejects.toMatchObject({ code: "version_mismatch", status: 409 });
  });
});

// The runtime wraps capped lists in an object with `truncated`; the client
// hands the screens the list itself.
describe("http client answers", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const answer = (status: number, body: unknown) =>
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify(body), { status })),
    );
  const change = { path: "a.ts", status: "added", old: null, new: ["x"] };

  it("unwraps commit and checkout changes", async () => {
    answer(200, { files: [change], truncated: false });
    expect(await createHttpClient().getCommitChanges("r1", "abc")).toEqual([change]);
    expect(await createHttpClient().getChanges("co-1")).toEqual([change]);
  });

  it("unwraps a tree", async () => {
    answer(200, { paths: ["a.ts"], truncated: false });
    expect(await createHttpClient().getTree("r1", "abc")).toEqual(["a.ts"]);
  });

  it("unwraps a file's lines and gives null for a missing file", async () => {
    answer(200, { path: "a.ts", lines: ["x"] });
    expect(await createHttpClient().getFile("r1", "abc", "a.ts")).toEqual(["x"]);
    answer(404, { error: { code: "not_found", message: "no such file at that commit" } });
    expect(await createHttpClient().getFile("r1", "abc", "gone.ts")).toBeNull();
  });

  it("gives a project's diagram, and null for a project without one", async () => {
    const diagram = { projectId: "p1", updatedAt: "2026-12-04T09:00:00Z", bytes: 9, url: "/api/v1/projects/p1/diagram:render?v=1" };
    answer(200, diagram);
    expect(await createHttpClient().getDiagram("p1")).toEqual(diagram);
    answer(404, { error: { code: "not_found", message: "this project has no diagram" } });
    expect(await createHttpClient().getDiagram("p2")).toBeNull();
    answer(500, { error: { code: "internal", message: "disk" } });
    await expect(createHttpClient().getDiagram("p1")).rejects.toThrow("internal");
  });
});

// A fake EventSource that records every connection the client opens.
class FakeSource {
  static opened: FakeSource[] = [];
  private listener: ((m: { data: string }) => void) | null = null;
  closed = false;
  constructor(readonly url: string) {
    FakeSource.opened.push(this);
  }
  addEventListener(type: string, fn: (m: { data: string }) => void) {
    if (type === "message") {
      this.listener = fn;
    }
  }
  close() {
    this.closed = true;
  }
  emit(e: object) {
    this.listener?.({ data: JSON.stringify(e) });
  }
}

describe("http client events", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    FakeSource.opened = [];
  });

  it("shares one connection between subscribers", () => {
    vi.stubGlobal("EventSource", FakeSource);
    const c = createHttpClient();
    const got: string[][] = [[], [], []];
    const stops = got.map((list) => c.subscribe((e) => list.push(e.type)));

    expect(FakeSource.opened).toHaveLength(1);
    expect(FakeSource.opened[0].url).toBe("/api/v1/events");

    FakeSource.opened[0].emit({ type: "run.started", runId: "r1", checkoutId: "c1" });
    expect(got).toEqual([["run.started"], ["run.started"], ["run.started"]]);

    stops[0]();
    FakeSource.opened[0].emit({ type: "run.finished", runId: "r1", checkoutId: "c1" });
    expect(got).toEqual([["run.started"], ["run.started", "run.finished"], ["run.started", "run.finished"]]);
    expect(FakeSource.opened[0].closed).toBe(false);
  });

  it("closes the connection when the last subscriber leaves and opens a new one after", () => {
    vi.stubGlobal("EventSource", FakeSource);
    const c = createHttpClient();
    const a = c.subscribe(() => {});
    const b = c.subscribe(() => {});
    a();
    a();
    expect(FakeSource.opened[0].closed).toBe(false);
    b();
    expect(FakeSource.opened[0].closed).toBe(true);

    c.subscribe(() => {});
    expect(FakeSource.opened).toHaveLength(2);
    expect(FakeSource.opened[1].closed).toBe(false);
  });

  it("keeps delivering when one subscriber throws", () => {
    vi.stubGlobal("EventSource", FakeSource);
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    const c = createHttpClient();
    const got: string[] = [];
    c.subscribe(() => {
      throw new Error("boom");
    });
    c.subscribe((e) => got.push(e.type));
    FakeSource.opened[0].emit({ type: "run.queued", runId: "r1", checkoutId: "c1" });
    expect(got).toEqual(["run.queued"]);
    expect(logged).toHaveBeenCalledOnce();
    logged.mockRestore();
  });
});
