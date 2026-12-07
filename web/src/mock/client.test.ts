import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { RuntimeEvent, SkillsOverview } from "../api/types";
import { createMockClient } from "./client";
import { mockDiagramPages, mockRepos } from "./projects";
import { lineDiff } from "../model/diff";
import { remoteStatus } from "../model/remote";

// shop-api, the repository the mock has history for.
const SHOP = mockRepos[0].id;

describe("mock repositories", () => {
  it("serves history under the repository id: shop-api has commits, other repositories none", async () => {
    const api = createMockClient();
    const { repos } = await api.listProjects();
    const shop = repos.find((r) => r.name === "shop-api")!;
    const billing = repos.find((r) => r.name === "billing-api")!;
    expect((await api.getRepoGraph(shop.id)).commits.length).toBeGreaterThan(0);
    const empty = await api.getRepoGraph(billing.id);
    expect(empty.repo).toBe("billing-api");
    expect(empty.commits).toEqual([]);
    await expect(api.getRepoGraph("no-such-repo")).rejects.toThrow("not_found");
  });
});

describe("mock repo graph", () => {
  it("is a closed DAG whose ahead and behind match the checkouts", async () => {
    const api = createMockClient();
    const graph = await api.getRepoGraph(SHOP);
    const byId = new Map(graph.commits.map((c) => [c.sha, c]));
    for (const c of graph.commits) {
      for (const p of c.parents) {
        expect(byId.has(p), `${c.sha} parent ${p}`).toBe(true);
      }
    }
    const reach = (sha: string) => {
      const seen = new Set<string>();
      const stack = [sha];
      while (stack.length) {
        const s = stack.pop()!;
        if (!seen.has(s)) {
          seen.add(s);
          stack.push(...byId.get(s)!.parents);
        }
      }
      return seen;
    };
    const baseHead = graph.branches.find((b) => b.name === graph.base)!.sha;
    const fromBase = reach(baseHead);

    for (const lane of (await api.listCheckouts()).filter((c) => c.repoId === SHOP)) {
      const branch = graph.branches.find((b) => b.checkoutId === lane.id);
      expect(branch, lane.branch).toBeDefined();
      const fromHead = reach(branch!.sha);
      expect([...fromHead].filter((s) => !fromBase.has(s)).length, `${lane.branch} ahead`).toBe(lane.ahead);
      expect([...fromBase].filter((s) => !fromHead.has(s)).length, `${lane.branch} behind`).toBe(lane.behind);
    }
  });

  it("uses full 40-character SHAs, as Git and the graph component do", async () => {
    const { commits } = await createMockClient().getRepoGraph(SHOP);
    for (const c of commits) {
      expect(c.sha).toMatch(/^[0-9a-f]{40}$/);
    }
  });

  it("has teammates' pushes on origin/main and origin refs for pushed branches", async () => {
    const graph = await createMockClient().getRepoGraph(SHOP);
    expect(graph.fetchedAt).toBeDefined();
    expect(remoteStatus(graph, "main")).toEqual({ upstream: "origin/main", ahead: 0, behind: 2 });
    expect(remoteStatus(graph, "feat/order-refund")).toEqual({ upstream: "origin/feat/order-refund", ahead: 1, behind: 0 });
    expect(remoteStatus(graph, "fix/payment-timeout")).toEqual({ upstream: "origin/fix/payment-timeout", ahead: 0, behind: 0 });
    expect(remoteStatus(graph, "feat/search-index").upstream).toBeNull();
    expect(remoteStatus(graph, "refactor/user-repository").upstream).toBeNull();
  });

  it("gives commits only the fields of the API: sha, parents, subject, author, date, verdict", async () => {
    const { commits } = await createMockClient().getRepoGraph(SHOP);
    for (const c of commits) {
      expect(Object.keys(c).toSorted()).toEqual(["at", "author", "message", "parents", "sha", "verdict"]);
    }
  });

  it("serves runs in the run model: tests judged by exit code, with logs", async () => {
    const api = createMockClient();
    const c = (await api.listCheckouts()).find((x) => x.branch === "fix/payment-timeout")!;
    const run = await api.getRun(c.lastRunId!);
    expect(run.status).toBe("finished");
    expect(run.result).toBe("failed");
    const apiTest = run.tests.find((t) => t.name === "api")!;
    expect(apiTest.mode).toBe("out-of-process");
    expect(apiTest.result).toBe("failed");
    expect(apiTest.exitCode).toBe(1);
    const log = await api.getRunLog(run.id, "api");
    expect(log).toContain("PaymentClientTest > capture_is_idempotent FAILED");
    expect(log).toContain("BUILD FAILED");
  });

  it("names a new failure's cases and their lines in the log", async () => {
    const api = createMockClient();
    const c = (await api.listCheckouts()).find((x) => x.branch === "fix/payment-timeout")!;
    const run = await api.getRun(c.lastRunId!);
    const apiTest = run.tests.find((t) => t.name === "api")!;
    expect(apiTest.cases?.map((k) => [k.suite, k.name, k.state])).toEqual([
      ["PaymentClientTest", "capture_is_idempotent", "new_failure"],
      ["OrderApiTest", "checkout_with_slow_gateway", "new_failure"],
    ]);
    expect([apiTest.newFailures, apiTest.baseFailures, apiTest.caseCounts?.failed]).toEqual([2, 0, 2]);
    const log = (await api.getRunLog(run.id, "api")).split("\n");
    for (const [i, k] of (apiTest.cases ?? []).entries()) {
      expect(log[k.log!.from - 1]).toBe(`[redpact] failed case ${i + 1} of 2: ${k.suite} > ${k.name}`);
      expect(log.slice(k.log!.from - 1, k.log!.to).join("\n")).toContain(k.message!);
    }
  });

  it("has a running run with one test done, and a test that did not finish", async () => {
    const api = createMockClient();
    const checkouts = await api.listCheckouts();
    const running = await api.getRun(checkouts.find((x) => x.branch === "feat/search-index")!.lastRunId!);
    expect(running.tests.map((t) => [t.name, t.status, t.result])).toEqual([
      ["unit", "finished", "passed"],
      ["api", "running", undefined],
    ]);
    expect(await api.getRunLog(running.id, "api")).toContain("> Task :apiTest");
    const broken = checkouts.find((x) => x.branch === "feat/stock-alerts")!;
    expect(broken.verdict).toEqual({ state: "unverified", reasons: ["not_run"] });
    const api2 = (await api.getRun(broken.lastRunId!)).tests.find((t) => t.name === "api")!;
    expect([api2.result, api2.detail]).toEqual([
      "runner_failed",
      "the shell could not run the command (exit 126): a program it calls is not executable; redpact doctor lists what is missing",
    ]);
  });

  it("lists commits newest first", async () => {
    const { commits } = await createMockClient().getRepoGraph(SHOP);
    const times = commits.map((c) => Date.parse(c.at));
    expect(times.toSorted((a, b) => b - a)).toEqual(times);
  });
});

describe("mock work board", () => {
  it("describes every checkout as a task with its changes and activity", async () => {
    const api = createMockClient();
    const board = await api.getWork("r1");
    const lanes = (await api.listCheckouts()).filter((c) => c.repoId === SHOP);
    expect(board.items.map((w) => w.checkoutId).toSorted()).toEqual(lanes.map((l) => l.id).toSorted());
    for (const w of board.items) {
      const lane = lanes.find((l) => l.id === w.checkoutId)!;
      expect(w.title, "work is named by its branch").toBe(w.branch);
      expect(w.files.length, w.branch).toBeGreaterThan(0);
      expect([w.ahead, w.behind]).toEqual([lane.ahead, lane.behind]);
      expect(w.activity.filter((e) => e.kind === "commit").length, w.branch).toBe(w.ahead);
      const times = w.activity.map((e) => Date.parse(e.at));
      expect(
        times.toSorted((a, b) => a - b),
        w.branch,
      ).toEqual(times);
      expect(Date.parse(w.forkedAt)).toBeLessThanOrEqual(times[0]);
    }
  });

  it("gives every worktree an agent session, working only where the agent is working", async () => {
    const board = await createMockClient().getWork("r1");
    for (const w of board.items) {
      expect(w.session, w.branch).not.toBeNull();
      const busy = ["running", "thinking", "using_tool"].includes(w.session!.state);
      expect(busy, w.branch).toBe(w.agentState === "working");
    }
    expect(board.items.find((w) => w.branch === "fix/payment-timeout")?.session?.state).toBe("awaiting_approval");
  });

  it("has uncommitted changes newer than the last commit where a worktree is dirty", async () => {
    const board = await createMockClient().getWork("r1");
    const dirty = board.items.filter((w) => w.uncommitted);
    expect(dirty.map((w) => w.branch).toSorted()).toEqual(["feat/search-index", "fix/payment-timeout"]);
    for (const w of dirty) {
      const lastCommit = w.activity.filter((e) => e.kind === "commit").at(-1)!;
      expect(Date.parse(w.uncommitted!.at), w.branch).toBeGreaterThan(Date.parse(lastCommit.at));
    }
  });

  it("lists base commits from the oldest fork point, and each task's fork commit", async () => {
    const board = await createMockClient().getWork("r1");
    const mostBehind = Math.max(...board.items.map((w) => w.behind));
    expect(board.baseCommits.length).toBe(mostBehind + 1);
    for (const w of board.items) {
      const at = board.baseCommits.findIndex((c) => c.sha === w.forkedFrom);
      expect(at, w.branch).toBeGreaterThanOrEqual(0);
      // baseCommits is newest first, so the commits before the fork are the
      // ones it is behind.
      expect(at, w.branch).toBe(w.behind);
    }
  });
});

describe("mock changes", () => {
  it("gives each changed file content whose diff matches the task's file stats", async () => {
    const api = createMockClient();
    for (const w of (await api.getWork("r1")).items) {
      const changes = await api.getChanges(w.checkoutId);
      expect(
        changes.map((c) => c.path),
        w.branch,
      ).toEqual(w.files.map((f) => f.path));
      for (const c of changes) {
        const lines = lineDiff(c.old, c.new).flatMap((h) => h.lines);
        const stat = w.files.find((f) => f.path === c.path)!;
        expect([lines.filter((l) => l.kind === "add").length, lines.filter((l) => l.kind === "del").length], c.path).toEqual([
          stat.insertions,
          stat.deletions,
        ]);
        expect(c.status, c.path).toBe(c.old === null ? "added" : c.new === null ? "deleted" : "modified");
      }
    }
  });
});

describe("mock commit changes", () => {
  it("splits a task's files across its commits, each file in exactly one commit", async () => {
    const api = createMockClient();
    const graph = await api.getRepoGraph(SHOP);
    for (const w of (await api.getWork("r1")).items) {
      const head = graph.branches.find((b) => b.checkoutId === w.checkoutId)!.sha;
      const shas: string[] = [];
      for (let at = head, k = 0; k < w.ahead; k++) {
        shas.push(at);
        at = graph.commits.find((c) => c.sha === at)!.parents[0];
      }
      const paths = (await Promise.all(shas.map((s) => api.getCommitChanges(SHOP, s)))).flat().map((f) => f.path);
      expect(paths.toSorted(), w.branch).toEqual(w.files.map((f) => f.path).toSorted());
    }
  });

  it("gives base commits and working changes some files too", async () => {
    const api = createMockClient();
    const graph = await api.getRepoGraph(SHOP);
    const main = graph.branches.find((b) => b.name === "main")!.sha;
    expect((await api.getCommitChanges(SHOP, main)).length).toBeGreaterThan(0);
    const wip = await api.getCommitChanges(SHOP, "wip:co-3");
    expect(wip.length).toBe(2);
  });
});

describe("mock file tree", () => {
  it("has a task's files at its head but not on main", async () => {
    const api = createMockClient();
    const graph = await api.getRepoGraph(SHOP);
    const sha = (name: string) => graph.branches.find((b) => b.name === name)!.sha;
    const onMain = await api.getTree(SHOP, sha("main"));
    const onRefund = await api.getTree(SHOP, sha("feat/order-refund"));
    expect(onMain).toContain("README.md");
    expect(onMain).not.toContain("src/orders/RefundService.kt");
    expect(onRefund).toContain("src/orders/RefundService.kt");
    expect(onRefund).toContain("README.md");
  });

  it("returns the branch's version of a file it changed", async () => {
    const api = createMockClient();
    const graph = await api.getRepoGraph(SHOP);
    const head = graph.branches.find((b) => b.name === "feat/order-refund")!.sha;
    const change = (await api.getChanges("co-1")).find((f) => f.path === "src/orders/OrderController.kt")!;
    expect(await api.getFile(SHOP, head, "src/orders/OrderController.kt")).toEqual(change.new);
    expect(await api.getFile(SHOP, head, "no/such/file")).toBeNull();
  });
});

describe("mock delivery", () => {
  const item = async (api: ReturnType<typeof createMockClient>, branch: string) =>
    (await api.getWork("r1")).items.find((w) => w.branch === branch)!;

  // The mock merge manager takes one step per STEP of time.
  const STEP = 100;
  const step = () => vi.advanceTimersByTimeAsync(STEP);
  const stateOf = async (api: ReturnType<typeof createMockClient>, branch: string) => (await item(api, branch)).delivery.state;
  const conflicted = ["build.gradle.kts", "src/main/kotlin/config/SecurityConfig.kt"];

  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("queues a branch in review, merges it, and lands a merge commit on the target", async () => {
    const api = createMockClient({ stepMs: STEP });
    const w = await item(api, "feat/coupon-api");
    expect(w.delivery).toMatchObject({ state: "none", how: "", into: "", conflicts: [] });
    const before = await api.getRepoGraph(SHOP);
    const mainBefore = before.branches.find((b) => b.name === "main")!.sha;
    const events: RuntimeEvent[] = [];
    const stop = api.subscribe((e) => events.push(e));

    const d = await api.deliver(w.checkoutId, 1, "merge", "main");
    const head = (await api.getReport(w.checkoutId)).facts.head;
    expect(d).toMatchObject({ state: "queued", how: "merge", into: "main", head, commit: "", runId: "", reason: "" });
    expect((await api.getReport(w.checkoutId)).state).toBe("merging");
    expect((await api.getCheckout(w.checkoutId)).report?.state).toBe("merging");

    await step();
    expect(await stateOf(api, "feat/coupon-api")).toBe("merging");
    await step();
    stop();
    const merged = (await item(api, "feat/coupon-api")).delivery;
    expect(merged).toMatchObject({ state: "merged", into: "main", head, reason: "", agentId: "" });
    expect((await api.getReport(w.checkoutId)).state).toBe("merged");
    expect((await item(api, "feat/coupon-api")).report?.state).toBe("merged");

    // The merge commit joins the target's old tip with the delivered head.
    const after = await api.getRepoGraph(SHOP);
    expect(after.branches.find((b) => b.name === "main")!.sha).toBe(merged.commit);
    const commit = after.commits.find((c) => c.sha === merged.commit)!;
    expect(commit.parents).toEqual([mainBefore, head]);
    expect(commit.message).toBe("Merge branch 'feat/coupon-api' into main");
    expect((await api.getWork(SHOP)).baseCommits[0].sha).toBe(merged.commit);

    // Merging is not testing: no run is made on the merged code.
    expect(merged.runId).toBe("");

    // Every change says so, with the report's state and the delivery.
    const merges = events.filter((e) => e.type === "merge.state");
    expect(merges.map((e) => [e.state, e.delivery.state])).toEqual([
      ["merging", "queued"],
      ["merging", "merging"],
      ["merged", "merged"],
    ]);
    expect(events.filter((e) => e.type === "report.updated")).toHaveLength(3);
  });

  it("refuses what the merge manager refuses", async () => {
    const api = createMockClient({ stepMs: STEP });
    const draft = (await item(api, "feat/search-index")).checkoutId;
    const review = (await item(api, "feat/coupon-api")).checkoutId;
    await expect(api.deliver(draft, 0, "merge", "main")).rejects.toMatchObject({ code: "not_reviewable", status: 409 });
    await expect(api.deliver(review, 7, "merge", "main")).rejects.toMatchObject({ code: "version_mismatch", status: 409 });
    // A pull request names the origin the person confirmed.
    await expect(api.deliver(review, 1, "pr", "main", true, "git@github.com:someone/else.git")).rejects.toMatchObject({
      code: "remote_changed",
      status: 409,
    });
    for (const into of ["feat/coupon-api", "no-such-branch", "origin/main"]) {
      await expect(api.deliver(review, 1, "merge", into)).rejects.toMatchObject({ code: "invalid_request", status: 400 });
    }
    await expect(api.deliver("no-such", 1, "merge", "main")).rejects.toMatchObject({ code: "not_found", status: 404 });
    await expect(api.spawnFix(review)).rejects.toMatchObject({ code: "no_conflict", status: 409 });
    await expect(api.spawnFix("no-such")).rejects.toMatchObject({ code: "not_found", status: 404 });

    await api.deliver(review, 1, "merge", "main");
    await expect(api.deliver(review, 1, "merge", "main")).rejects.toMatchObject({ code: "already_delivering", status: 409 });
    await step();
    await expect(api.deliver(review, 1, "merge", "main")).rejects.toMatchObject({ code: "already_delivering", status: 409 });
    await step();
    // Merged work is not waiting for review any more.
    await expect(api.deliver(review, 1, "merge", "main")).rejects.toMatchObject({ code: "not_reviewable", status: 409 });
  });

  it("pushes a branch in review and opens a pull request, leaving the local target alone", async () => {
    const api = createMockClient({ stepMs: STEP });
    const w = await item(api, "feat/coupon-api");
    const options = await api.getDeliveryOptions(w.checkoutId);
    expect(options).toEqual({ how: "merge", pr: { available: true, reason: "", remote: "git@github.com:acme/shop.git" } });
    const mainBefore = (await api.getRepoGraph(SHOP)).branches.find((b) => b.name === "main")!.sha;

    const d = await api.deliver(w.checkoutId, 1, "pr", "main", true, options.pr.remote);
    expect(d).toMatchObject({ state: "queued", how: "pr", into: "main", url: "" });
    await step();
    expect((await item(api, "feat/coupon-api")).delivery.state).toBe("pushing");
    await step();
    const open = (await item(api, "feat/coupon-api")).delivery;
    expect(open).toMatchObject({ state: "pr_open", how: "pr", into: "main" });
    expect(open.url).toMatch(/^https:\/\/github\.com\/acme\/shop\/pull\/\d+$/);
    expect((await api.getReport(w.checkoutId)).state).toBe("pr_open");
    expect((await api.getRepoGraph(SHOP)).branches.find((b) => b.name === "main")!.sha).toBe(mainBefore);
    // An open pull request stands for its version: nothing more to deliver.
    await expect(api.deliver(w.checkoutId, 1, "merge", "main")).rejects.toMatchObject({ code: "not_reviewable" });
  });

  it("opens no pull request from a branch that lacks origin's target, and sends it back", async () => {
    const api = createMockClient({ stepMs: STEP });
    const w = await item(api, "chore/upgrade-spring");
    const options = await api.getDeliveryOptions(w.checkoutId);
    await api.deliver(w.checkoutId, 1, "pr", "main", true, options.pr.remote);
    await step();
    await step();
    const d = (await item(api, "chore/upgrade-spring")).delivery;
    expect(d).toMatchObject({ state: "failed", reason: "base_not_merged", url: "" });
    expect(d.agentId).toBe("");
    const report = await api.getReport(w.checkoutId);
    const requests = report.changeRequests.filter((c) => c.open && c.by === "redpact").map((c) => c.body);
    expect(requests).toEqual([expect.stringContaining("merge origin/main into this branch")]);
  });

  it("stops on a conflict with a change request, and lets the merge agent resolve it", async () => {
    const api = createMockClient({ stepMs: STEP });
    const w = await item(api, "chore/upgrade-spring");
    await api.deliver(w.checkoutId, 1, "merge", "main", false);
    await step();
    await step();
    const d = (await item(api, "chore/upgrade-spring")).delivery;
    expect(d).toMatchObject({ state: "conflict", reason: "conflict", conflicts: conflicted, commit: "", runId: "" });
    const report = await api.getReport(w.checkoutId);
    expect(report.state).toBe("merge_failed");
    // The conflict goes back to the worktree's agent as a change request.
    const request = report.changeRequests.find((c) => c.open)!;
    expect(request.body).toContain("build.gradle.kts");
    expect(request.body).toContain("src/main/kotlin/config/SecurityConfig.kt");
    // Redpact's own request keeps the failed merge standing, so the merge
    // agent can still be asked.
    expect(request.by).toBe("redpact");

    const fixing = await api.spawnFix(w.checkoutId);
    expect(fixing).toMatchObject({ state: "resolving", reason: "", conflicts: conflicted });
    expect(fixing.agentId).not.toBe("");
    expect((await api.getReport(w.checkoutId)).state).toBe("merging");
    await expect(api.spawnFix(w.checkoutId)).rejects.toMatchObject({ code: "no_conflict", status: 409 });
    await step();
    // The tests still decide after the agent.
    expect(await stateOf(api, "chore/upgrade-spring")).toBe("merging");
    await step();
    const merged = (await item(api, "chore/upgrade-spring")).delivery;
    expect(merged).toMatchObject({ state: "merged", conflicts: conflicted, agentId: fixing.agentId });
    expect(merged.commit).not.toBe("");
    expect((await api.getReport(w.checkoutId)).state).toBe("merged");
  });

  it("hands a conflict straight to the merge agent when asked to", async () => {
    const api = createMockClient({ stepMs: STEP });
    const w = await item(api, "chore/upgrade-spring");
    await api.deliver(w.checkoutId, 1, "merge", "main", true);
    const seen: string[] = [];
    for (let i = 0; i < 4; i++) {
      await step();
      seen.push(await stateOf(api, "chore/upgrade-spring"));
    }
    expect(seen).toEqual(["merging", "resolving", "merging", "merged"]);
    // No conflict was left for the worktree's agent.
    expect((await api.getReport(w.checkoutId)).changeRequests.filter((c) => c.open)).toEqual([]);
  });

  it("works on one delivery at a time, each on the branch the one before left behind", async () => {
    const api = createMockClient({ stepMs: STEP });
    const first = (await item(api, "feat/coupon-api")).checkoutId;
    const second = (await item(api, "feat/order-refund")).checkoutId;
    await api.deliver(first, 1, "merge", "main");
    await api.deliver(second, 1, "merge", "main");
    await step();
    expect([await stateOf(api, "feat/coupon-api"), await stateOf(api, "feat/order-refund")]).toEqual(["merging", "queued"]);
    await step();
    expect([await stateOf(api, "feat/coupon-api"), await stateOf(api, "feat/order-refund")]).toEqual(["merged", "queued"]);
    await step();
    await step();
    const a = (await item(api, "feat/coupon-api")).delivery;
    const b = (await item(api, "feat/order-refund")).delivery;
    expect(b.state).toBe("merged");
    const graph = await api.getRepoGraph(SHOP);
    expect(graph.commits.find((c) => c.sha === b.commit)!.parents[0]).toBe(a.commit);
  });

  it("merges the commits of a worktree that has uncommitted changes", async () => {
    const api = createMockClient({ stepMs: STEP });
    const w = await item(api, "fix/payment-timeout");
    await api.deliver(w.checkoutId, 2, "merge", "main");
    await step();
    await step();
    expect((await item(api, "fix/payment-timeout")).delivery.state).toBe("merged");
    expect((await api.getReport(w.checkoutId)).state).toBe("merged");
  });
});

// The report rules, as far as the screens need them.
describe("mock reports", () => {
  const idOf = async (api: ReturnType<typeof createMockClient>, branch: string) =>
    (await api.listCheckouts()).find((c) => c.branch === branch)!.id;

  it("answers a report under the checkout's id, with the facts Redpact knows", async () => {
    const api = createMockClient();
    const id = await idOf(api, "fix/payment-timeout");
    const r = await api.getReport(id);
    expect(r).toMatchObject({ id, checkoutId: id, version: 2, state: "review" });
    expect(r.summary?.text).toContain("payment client timeout");
    expect(r.summary?.stale).toBe(false);
    expect(r.facts).toMatchObject({ branch: "fix/payment-timeout", base: "main", ahead: 2, uncommitted: true });
    expect(r.facts.verdict).toEqual({ state: "blocked", reasons: ["new_failures"] });
    expect(r.facts.newFailures).toEqual(["api"]);
    expect(r.facts.files).toEqual({ changed: 3, insertions: 66, deletions: 9 });
    // Commits are base..HEAD, newest first, with their verdicts.
    expect(r.facts.commits.map((c) => c.message)).toEqual(["Raise payment client timeout to 10s", "Retry payment capture once on 504"]);
    expect(r.facts.head).toBe(r.facts.commits[0].sha);
    expect(r.facts.commits[0].verdict).toBe("blocked");
    // The first summary was sent back once; the second closed that request.
    expect(r.changeRequests).toMatchObject([{ id: 1, open: false }]);
  });

  it("gives every sample worktree a summary, and keeps one draft waiting on a change request", async () => {
    const api = createMockClient();
    for (const c of (await api.listCheckouts()).filter((x) => x.repoId === SHOP)) {
      const r = await api.getReport(c.id);
      expect(r.summary?.text.length, c.branch).toBeGreaterThan(400);
      // Reports leave code diffs to the Changes tab.
      expect(r.summary?.text, c.branch).not.toContain("<rp-diff");
    }
    const id = await idOf(api, "feat/search-index");
    const r = await api.getReport(id);
    expect(r).toMatchObject({ id, version: 1, state: "draft" });
    expect(r.changeRequests).toMatchObject([{ id: 1, open: true }]);
    expect((await api.getCheckout(id)).report?.state).toBe("draft");
    await expect(api.getReport("no-such")).rejects.toMatchObject({ code: "not_found", status: 404 });
  });

  it("keeps reports in every state a person meets, and the conflicted paths of a run", async () => {
    const api = createMockClient();
    const states: Record<string, string> = {};
    for (const c of (await api.listCheckouts()).filter((x) => x.repoId === SHOP)) {
      states[c.branch] = (await api.getReport(c.id)).state;
      // The lists show the same state, under the checkout's id.
      expect(c.report?.state ?? "draft").toBe(states[c.branch]);
      expect(c.report?.id ?? c.id).toBe(c.id);
    }
    expect(states).toEqual({
      "feat/order-refund": "review",
      "fix/payment-timeout": "review",
      "feat/search-index": "draft",
      "chore/upgrade-spring": "review",
      "feat/coupon-api": "review",
      "refactor/user-repository": "review",
      "feat/stock-alerts": "review",
    });
    const spring = await api.getReport(await idOf(api, "chore/upgrade-spring"));
    expect(spring.facts.conflicts).toEqual(["build.gradle.kts", "src/main/kotlin/config/SecurityConfig.kt"]);
    expect((await api.getRun(spring.facts.runId!)).conflicts).toEqual(spring.facts.conflicts);
  });

  it("opens a change request, which numbers it and makes the report a draft", async () => {
    const api = createMockClient();
    const id = await idOf(api, "fix/payment-timeout");
    const events: unknown[] = [];
    const stop = api.subscribe((e) => events.push(e));
    const r = await api.requestChanges(id, "Add an idempotency key.");
    stop();
    expect(r.state).toBe("draft");
    expect(events).toMatchObject([{ type: "report.updated", reportId: id, checkoutId: id }]);
    expect(r.changeRequests).toMatchObject([
      { id: 1, open: false },
      { id: 2, body: "Add an idempotency key.", open: true },
    ]);
    expect((await api.getCheckout(id)).report?.state).toBe("draft");
    await expect(api.requestChanges(id, "  ")).rejects.toMatchObject({ code: "invalid_request", status: 400 });
  });

  it("builds a change request from failed cases of a run, after the person's note", async () => {
    const api = createMockClient();
    const id = await idOf(api, "fix/payment-timeout");
    const runId = (await api.getReport(id)).facts.runId!;
    const apiTest = (await api.getRun(runId)).tests.find((t) => t.name === "api")!;
    expect(apiTest.cases?.map((c) => [c.suite, c.name, c.state])).toEqual([
      ["PaymentClientTest", "capture_is_idempotent", "new_failure"],
      ["OrderApiTest", "checkout_with_slow_gateway", "new_failure"],
    ]);
    const r = await api.requestChanges(id, "Look at the retry.", { run: runId, test: "api", cases: [1] });
    const body = r.changeRequests.find((c) => c.open)!.body;
    expect(body.startsWith("Look at the retry.")).toBe(true);
    expect(body).toContain("OrderApiTest > checkout_with_slow_gateway");
    expect(body).not.toContain("capture_is_idempotent");
    // Cases alone are enough; a case that is not there is refused.
    await expect(api.requestChanges(id, "", { run: runId, test: "api", cases: [] })).rejects.toMatchObject({ code: "invalid_request" });
    await expect(api.requestChanges(id, "", { run: runId, test: "api", cases: [9] })).rejects.toMatchObject({ code: "invalid_request" });
    expect((await api.requestChanges(id, "", { run: runId, test: "api", cases: [0] })).changeRequests.at(-1)?.body).toContain(
      "capture_is_idempotent",
    );
  });

  it("answers what changed from the version before", async () => {
    const api = createMockClient();
    const id = await idOf(api, "fix/payment-timeout");
    const d = await api.getVersionDiff(id, 2);
    expect(d).toMatchObject({ reportId: id, version: 2, from: { version: 1 }, to: { version: 2 }, rewritten: false });
    expect(d.commits.length).toBeGreaterThan(0);
    expect(d.changeRequests).toMatchObject([{ id: 1, open: false }]);
    await expect(api.getVersionDiff(id, 1)).rejects.toMatchObject({ code: "first_version", status: 422 });
    await expect(api.getVersionDiff(id, 3)).rejects.toMatchObject({ code: "unknown_version", status: 404 });
  });
});

describe("mock client", () => {
  it("starts a new run on retest and notifies subscribers", async () => {
    const api = createMockClient();
    const lane = (await api.listCheckouts())[0];
    const events: string[] = [];
    const stop = api.subscribe((e) => events.push(e.type));

    const run = await api.retest(lane.id);

    stop();
    // A run waits in the queue first: queued, then running.
    expect(run.status).toBe("queued");
    expect(run.verdict.reasons).toEqual(["not_run"]);
    expect(events).toContain("run.queued");
  });
});

describe("mock skills", () => {
  const COMMERCE = "a1c4e9f02b7d";
  const states = (o: SkillsOverview) => o.agents.map((a) => [a.target, a.places.map((p) => `${p.repoName ?? p.scope}:${p.state}`)]);

  it("lists Claude in user scope and in each repository of the project, then Codex", async () => {
    const api = createMockClient();
    expect(states(await api.listSkills(COMMERCE))).toEqual([
      ["claude", ["user:installed", "shop-api:installed", "billing-api:update_available", "web:conflict"]],
      ["codex", ["user:not_installed", "shop-api:not_installed", "billing-api:not_installed", "web:not_installed"]],
    ]);
    expect(states(await api.listSkills())).toEqual([
      ["claude", ["user:installed"]],
      ["codex", ["user:not_installed"]],
    ]);
  });

  it("updates a file Redpact wrote, and then has nothing left to do", async () => {
    const api = createMockClient();
    const billing = mockRepos.find((r) => r.name === "billing-api")!.id;
    const first = await api.installSkill({ target: "claude", scope: "repo", repo: billing });
    expect(first.action).toBe("updated");
    expect(first.path).toBe("~/src/billing-api/.claude/skills/redpact/SKILL.md");
    expect((await api.installSkill({ target: "claude", scope: "repo", repo: billing })).action).toBe("unchanged");
    const after = await api.listSkills(COMMERCE);
    expect(after.agents[0].places.find((p) => p.repoId === billing)?.state).toBe("installed");
  });

  it("refuses what the runtime refuses and never overwrites a foreign file", async () => {
    const api = createMockClient();
    const web = mockRepos.find((r) => r.name === "web")!.id;
    await expect(api.installSkill({ target: "claude", scope: "repo", repo: web })).rejects.toMatchObject({
      code: "skill_conflict",
      status: 409,
    });
    expect(await api.installSkill({ target: "codex", scope: "repo", repo: web })).toMatchObject({
      path: "~/src/web/.agents/skills/redpact/SKILL.md",
      action: "created",
    });
    await expect(api.installSkill({ target: "claude", scope: "repo" })).rejects.toMatchObject({ code: "invalid_request", status: 400 });
    await expect(api.installSkill({ target: "claude", scope: "repo", repo: "nope" })).rejects.toMatchObject({
      code: "not_found",
      status: 404,
    });
    await expect(api.listSkills("nope")).rejects.toMatchObject({ code: "not_found", status: 404 });
    const after = await api.listSkills(COMMERCE);
    expect(after.agents[0].places.find((p) => p.repoId === web)?.state).toBe("conflict");
  });
});

describe("mock agent sign-in", () => {
  it("starts on the claude login, stores a token without ever answering it, and removes it", async () => {
    const api = createMockClient();
    expect(await api.getAgentSignIn()).toEqual({ way: "login", tokenStored: false });
    const stored = await api.storeAgentToken("sk-ant-oat01-mock");
    expect(stored).toEqual({ way: "token", tokenStored: true });
    expect(JSON.stringify(stored)).not.toContain("sk-ant");
    expect(await api.getAgentSignIn()).toEqual({ way: "token", tokenStored: true });
    expect(await api.clearAgentToken()).toEqual({ way: "login", tokenStored: false });
  });

  it("signs in through the browser: opens the page, takes its code once and stores the token", async () => {
    const api = createMockClient();
    expect(await api.getAgentLogin()).toEqual({ status: "none", wantsCode: false });
    const open = await api.startAgentLogin();
    expect(open).toMatchObject({ status: "open", wantsCode: true });
    expect(open.url?.startsWith("https://claude.com/cai/oauth/authorize?")).toBe(true);
    const done = await api.submitAgentLoginCode("Ab3_x9#Rk3m9");
    expect(done).toEqual({ status: "done", wantsCode: false });
    expect(JSON.stringify(done)).not.toContain("Ab3_x9");
    expect(await api.getAgentLogin()).toEqual({ status: "done", wantsCode: false });
    expect(await api.getAgentSignIn()).toEqual({ way: "token", tokenStored: true });
    await expect(api.submitAgentLoginCode("Ab3_x9#Rk3m9")).rejects.toMatchObject({ code: "no_login", status: 409 });
  });

  it("refuses a token with spaces or line breaks, as the runtime does", async () => {
    const api = createMockClient();
    for (const token of ["", "sk-ant oat", "sk-ant-oat\n"]) {
      await expect(api.storeAgentToken(token)).rejects.toMatchObject({ code: "invalid_token", status: 400 });
    }
    expect(await api.getAgentSignIn()).toEqual({ way: "login", tokenStored: false });
  });

  it("answers the fixed limits of every role on Claude", async () => {
    const limits = await createMockClient().getAgentLimits();
    expect(limits.harness).toBe("claude");
    expect(limits.timeoutMinutes).toBe(30);
    expect(limits.roles.map((r) => [r.role, r.writes, r.network])).toEqual([
      ["merge", "worktree", "none"],
      ["infra", "worktree", "socket"],
      ["ask", "nothing", "none"],
    ]);
  });
});

describe("mock architecture diagrams", () => {
  it("serves the page drawn for each project", async () => {
    const api = createMockClient();
    const { projects } = await api.listProjects();
    const commerce = projects.find((p) => p.name === "Commerce")!;
    const ledger = projects.find((p) => p.name === "Ledger")!;
    const d = (await api.getDiagram(commerce.id))!;
    expect(d.projectId).toBe(commerce.id);
    expect(Number.isNaN(Date.parse(d.updatedAt))).toBe(false);
    // The app frames only its own origin's pages, so the page is a file
    // the app's server serves; a data: URL would be blocked.
    expect(d.url).toMatch(/^\/.*commerce.*\.html/);
    expect(d.bytes).toBe(new TextEncoder().encode(mockDiagramPages[commerce.id].page).length);
    expect((await api.getDiagram(ledger.id))!.url).toMatch(/^\/.*ledger.*\.html/);
    for (const { page } of Object.values(mockDiagramPages)) {
      expect(page).toContain("<svg");
      expect(page).not.toContain("<script");
    }
    expect(mockDiagramPages[ledger.id].page).toContain("mock-bank");
  });
});
