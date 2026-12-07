import { ApiError, noDelivery, type Client, type FailureChoice } from "../api/client";
import { mockAgentLimits, seedAgentRuns, validToken } from "./agents";
import { mockFileChange } from "./files";
import { mockInbox } from "./inbox";
import { mockDiagramPages, mockEnvironment, mockProjects, mockRepos, mockStacks } from "./projects";
import { mockSkills } from "./skills";
import { checkMerge, conflictRequest, emptyReport, mergeFor, reportState, requestChanges, seedReport, type StoredReport } from "./reports";
import type {
  AgentLogin,
  AgentItem,
  AgentRecord,
  Checkout,
  Commit,
  Delivery,
  GraphBranch,
  GraphCommit,
  RepoGraph,
  Report,
  ReportRef,
  ReportState,
  Run,
  RuntimeEvent,
  SetupCheck,
  SessionState,
  TestCase,
  TestRun,
  UpdateView,
  Verdict,
  VerdictState,
  WorkBoard,
  WorkEvent,
  WorkEventKind,
  WorkItem,
} from "../api/types";

// In-memory runtime used by `npm run dev` and the preview build until the Go
// runtime serves the API. Each call to createMockClient starts from fresh data.

interface Seed {
  branch: string;
  verdict: Verdict | null;
  report: ReportState | null;
  // A change request the agent's first summary got; the summary is its second.
  sentBack?: string;
  queue: number | null;
  summary: string;
  // How the summary is written; text when left out.
  format?: "html" | "markdown";
  commits: [string, string][];
  failures: string[];
  // Why the api command did not run to its end (runner_failed).
  broken?: string;
  conflicts?: string[];
  result: "passed" | "failed" | "running";
  minutesAgo: number;
}

const seeds: Seed[] = [
  {
    branch: "feat/order-refund",
    verdict: { state: "ready", reasons: [] },
    report: "review",
    queue: null,
    format: "html",
    summary: [
      // A report made as a page: the change first, switchable, then
      // the diff that carries it, a checklist and what is left.
      "<style>",
      "body{padding:0}.hero{padding:28px 32px 24px;background:var(--rp-soft);border-bottom:1px solid var(--rp-line)}",
      "h1{margin:0 0 6px;font-size:22px}.lead{margin:0 0 18px;color:var(--rp-muted)}",
      ".switch{display:inline-flex;border:1px solid var(--rp-line);border-radius:999px;padding:2px;margin-bottom:14px}",
      ".switch button{border:0;background:none;padding:4px 14px;border-radius:999px;cursor:pointer}.switch button[aria-pressed=true]{background:var(--rp-bg);box-shadow:0 1px 2px rgba(0,0,0,.15)}",
      ".call{display:grid;grid-template-columns:1fr 1fr;gap:12px}.call pre{margin:0;padding:12px 14px;border-radius:10px;background:var(--rp-bg);border:1px solid var(--rp-line);white-space:pre-wrap}",
      ".ok{color:var(--rp-add)}.no{color:var(--rp-del)}section{padding:20px 32px;border-bottom:1px solid var(--rp-line)}h2{font-size:15px;margin:0 0 12px}",
      ".try label{display:flex;gap:8px;padding:4px 0}.try input:checked+span{color:var(--rp-muted);text-decoration:line-through}",
      ".grid{display:grid;grid-template-columns:1fr 1fr;gap:8px}.grid div{padding:10px 12px;border:1px solid var(--rp-line);border-radius:8px}.grid b{display:block;font-size:12px;color:var(--rp-muted);font-weight:500}",
      ".risk{background:var(--rp-warn-bg);color:var(--rp-fg);border-left:3px solid var(--rp-warn);padding:10px 14px;border-radius:6px}",
      "</style>",
      "<div class='hero'><h1>Orders can be partly refunded</h1>",
      "<p class='lead'>Support can refund part of an order through the API, and never more than was captured.</p>",
      "<div class='switch' role='group' aria-label='Compare'><button aria-pressed='false' data-show='before'>Before</button><button aria-pressed='true' data-show='after'>After</button></div>",
      "<div class='call' data-when='before' hidden><pre>POST /orders/481/refunds\n{ \"amount\": 10.00 }</pre><pre class='no'>404 Not Found\n\nFull refunds only, by hand\nin the payment console.</pre></div>",
      "<div class='call' data-when='after'><pre>POST /orders/481/refunds\n{ \"amount\": 10.00 }\n\nPOST /orders/481/refunds\n{ \"amount\": 25.00 }</pre><pre><span class='ok'>201 Created</span>  refunded 10.00 of 30.00\n\n<span class='no'>422 Unprocessable</span>\n\"only 20.00 is left to refund\"</pre></div></div>",
      "<section><h2>Where the limit is enforced</h2><rp-diff file='src/orders/OrderController.kt'></rp-diff>",
      "<p>The amount is checked against captures in <a data-file='src/orders/RefundService.kt'>RefundService.kt</a>, not in the controller, so jobs that refund get the same rule.</p></section>",
      "<section class='try'><h2>Try it by hand <span id='done' class='lead'></span></h2>",
      "<label><input type='checkbox'><span>Place an order of 30.00 and capture it.</span></label>",
      "<label><input type='checkbox'><span>Refund 10.00: answered 201.</span></label>",
      "<label><input type='checkbox'><span>Refund 25.00: refused with 422, nothing moves.</span></label></section>",
      "<section><h2>Decided</h2><div class='grid'><div><b>Chosen</b>Refunds are a table of their own</div><div><b>Left out</b>Negative order lines, which would change every order total report</div></div></section>",
      "<section><h2>Left</h2><p class='risk'>The payment mock does not cover chargebacks: a chargeback after a partial refund is not tested.</p></section>",
      "<script>",
      "document.querySelectorAll('.switch button').forEach(function(b){b.onclick=function(){document.querySelectorAll('.switch button').forEach(function(o){o.setAttribute('aria-pressed',String(o===b))});",
      "document.querySelectorAll('[data-when]').forEach(function(c){c.hidden=c.dataset.when!==b.dataset.show})}});",
      "var boxes=document.querySelectorAll('.try input');function count(){var n=0;boxes.forEach(function(x){if(x.checked)n++});document.getElementById('done').textContent=n+' of '+boxes.length}",
      "boxes.forEach(function(x){x.onchange=count});count();",
      "</script>",
    ].join(""),
    commits: [
      ["Add refund table migration", "claude"],
      ["Validate refund amount against captures", "claude"],
      ["Expose POST /orders/{id}/refunds", "claude"],
      ["Cover refund edge cases in api tests", "claude"],
    ],
    failures: [],
    result: "passed",
    minutesAgo: 12,
  },
  {
    branch: "fix/payment-timeout",
    verdict: { state: "blocked", reasons: ["new_failures"] },
    report: "review",
    sentBack: "Say what happens when the gateway answers after the retry.",
    queue: null,
    format: "markdown",
    summary: [
      "## Payments survive a slow gateway",
      "",
      "Raises the payment client timeout and **retries once** on 504.",
      "",
      "| | Before | After |",
      "|---|---|---|",
      "| Timeout | 5 s | 15 s |",
      "| On 504 | fail | retry once |",
      "",
      "### Risks left",
      "",
      "- Retries may double-charge without an idempotency key.",
    ].join("\n"),
    commits: [
      ["Retry payment capture once on 504", "codex"],
      ["Raise payment client timeout to 10s", "codex"],
    ],
    failures: ["PaymentClientTest.capture_is_idempotent", "OrderApiTest.checkout_with_slow_gateway"],
    result: "failed",
    minutesAgo: 30,
  },
  {
    branch: "feat/search-index",
    verdict: { state: "unverified", reasons: ["source_changed"] },
    report: null,
    queue: null,
    summary: "Work in progress: product search backed by a trigram index.",
    commits: [
      ["Add trigram index on product name", "claude"],
      ["Search endpoint with pagination", "claude"],
      ["WIP ranking", "claude"],
    ],
    failures: [],
    result: "running",
    minutesAgo: 2,
  },
  {
    branch: "chore/upgrade-spring",
    verdict: { state: "blocked", reasons: ["conflict"] },
    // In review all the same: its merge is the one that conflicts.
    report: "review",
    queue: null,
    summary: "Upgrades Spring Boot to 4.0 and replaces deprecated security config.",
    commits: [
      ["Bump Spring Boot to 4.0", "codex"],
      ["Replace WebSecurityConfigurerAdapter", "codex"],
      ["Fix test slices after upgrade", "codex"],
    ],
    failures: [],
    conflicts: ["build.gradle.kts", "src/main/kotlin/config/SecurityConfig.kt"],
    result: "passed",
    minutesAgo: 95,
  },
  {
    branch: "feat/coupon-api",
    verdict: { state: "ready", reasons: [] },
    report: "review",
    queue: 1,
    summary: "Coupon CRUD and apply-at-checkout. Decision: coupons stack only when marked stackable.",
    commits: [
      ["Coupon entity and repository", "claude"],
      ["Apply coupon at checkout", "claude"],
    ],
    failures: [],
    result: "passed",
    minutesAgo: 50,
  },
  {
    branch: "refactor/user-repository",
    verdict: { state: "stale", reasons: ["base_moved"] },
    report: "review",
    queue: null,
    summary: "Splits UserRepository into read and write repositories.",
    commits: [
      ["Split user repository", "codex"],
      ["Move queries to UserReadRepository", "codex"],
    ],
    failures: [],
    result: "passed",
    minutesAgo: 100,
  },
  {
    branch: "feat/stock-alerts",
    verdict: { state: "unverified", reasons: ["not_run"] },
    report: null,
    queue: null,
    summary: "Emails a customer when a watched product is back in stock.",
    commits: [
      ["Stock alert subscriptions", "claude"],
      ["Send back-in-stock emails", "claude"],
    ],
    failures: [],
    broken: "the shell could not run the command (exit 126): a program it calls is not executable; redpact doctor lists what is missing",
    result: "failed",
    minutesAgo: 8,
  },
];

// Task-level facts for the work views, keyed by branch. Event tuples are
// [minutes ago, kind, label, outcome].
type SeedEvent = [number, WorkEventKind, string, ("passed" | "failed")?];
// wip: [files, insertions, deletions, minutes ago] of uncommitted changes.
const work: Record<
  string,
  {
    agent: string;
    working?: boolean;
    wip?: [number, number, number, number];
    files: [string, number, number][];
    events: SeedEvent[];
  }
> = {
  "feat/order-refund": {
    agent: "claude",
    files: [
      ["db/migration/V14__refund.sql", 38, 0],
      ["src/orders/RefundService.kt", 142, 0],
      ["src/orders/OrderController.kt", 36, 4],
      ["src/payments/PaymentClient.kt", 18, 6],
      ["src/test/orders/RefundApiTest.kt", 78, 0],
    ],
    events: [
      [60, "test", "api: 1 new failure (refund over capture)", "failed"],
      [10, "report", "Report submitted for review"],
    ],
  },
  "fix/payment-timeout": {
    agent: "codex",
    wip: [1, 6, 2, 25],
    files: [
      ["src/payments/PaymentClient.kt", 41, 7],
      ["src/payments/RetryPolicy.kt", 23, 0],
      ["config/application.yml", 2, 2],
    ],
    events: [[28, "report", "Report submitted for review"]],
  },
  "feat/search-index": {
    agent: "claude",
    working: true,
    wip: [2, 34, 3, 1],
    files: [
      ["db/migration/V15__product_trigram.sql", 12, 0],
      ["src/search/SearchController.kt", 88, 0],
      ["src/search/Ranking.kt", 64, 4],
      ["src/catalog/ProductRepository.kt", 26, 0],
    ],
    events: [],
  },
  "chore/upgrade-spring": {
    agent: "codex",
    files: [
      ["build.gradle.kts", 12, 10],
      ["src/config/SecurityConfig.kt", 96, 140],
      ["src/test/support/TestSlices.kt", 40, 22],
      ["src/orders/OrderController.kt", 4, 4],
    ],
    events: [[92, "report", "Report submitted for review"]],
  },
  "feat/coupon-api": {
    agent: "claude",
    files: [
      ["db/migration/V13__coupon.sql", 24, 0],
      ["src/coupons/CouponService.kt", 77, 0],
      ["src/coupons/Coupon.kt", 58, 0],
      ["src/orders/CheckoutService.kt", 19, 3],
    ],
    events: [[48, "report", "Report submitted for review"]],
  },
  "refactor/user-repository": {
    agent: "codex",
    files: [
      ["src/users/UserRepository.kt", 12, 96],
      ["src/users/UserReadRepository.kt", 74, 0],
      ["src/users/UserWriteRepository.kt", 41, 0],
      ["src/auth/LoginService.kt", 6, 6],
    ],
    events: [
      [98, "report", "Report submitted for review"],
      [20, "base_moved", "main moved (Bump Kotlin to 2.3)"],
    ],
  },
  "feat/stock-alerts": {
    agent: "claude",
    files: [
      ["db/migration/V16__stock_alert.sql", 14, 0],
      ["src/alerts/StockAlertService.kt", 61, 0],
      ["src/catalog/ProductRepository.kt", 8, 2],
    ],
    events: [],
  },
};

// The agent session in each worktree: [state, detail, minutes ago].
const sessions: Record<string, [SessionState, string, number]> = {
  "feat/order-refund": ["waiting_for_input", "Done. Report submitted for review.", 10],
  "fix/payment-timeout": ["awaiting_approval", "Run ./gradlew apiTest --tests PaymentClientTest", 3],
  "feat/search-index": ["using_tool", "Edit src/search/Ranking.kt", 1],
  "chore/upgrade-spring": ["waiting_for_input", "Done. Report submitted for review.", 85],
  "feat/coupon-api": ["waiting_for_input", "Done. Report submitted for review.", 44],
  "refactor/user-repository": ["needs_response", "Keep UserRepository as a facade for old callers?", 18],
  "feat/stock-alerts": ["waiting_for_input", "The api tests did not run; asked for redpact doctor.", 6],
};

const NOW = Date.parse("2026-12-01T12:00:00Z");
const ago = (min: number) => new Date(NOW - min * 60_000).toISOString();
// Deterministic 40-character SHAs: five 32-bit hashes of n.
const hash = (n: number) =>
  [1, 2, 3, 4, 5].map((k) => (Math.imul(n * 2654435761 + k * 40503, 2246822519) >>> 0).toString(16).padStart(8, "0")).join("");

// buildTests makes a seed's two test commands, as settings.json would name
// them: in-process unit tests and out-of-process API tests, which carry the
// seed's failures. The API tests write JUnit results, so each failure
// is a case whose output Redpact appended to the log. A running seed's unit
// tests are done and its API tests still run; a broken seed's API tests did
// not run to their end.
function buildTests(s: Seed): { tests: TestRun[]; logs: Record<string, string> } {
  const unit: TestRun = {
    name: "unit",
    mode: "in-process",
    command: "./gradlew test",
    status: "finished",
    result: "passed",
    exitCode: 0,
    durationMs: 64_000,
    state: "healthy",
    runs: 1,
  };
  const api: TestRun = { name: "api", mode: "out-of-process", command: "./gradlew apiTest", status: "running" };
  const logs: Record<string, string> = {
    unit: ["> Task :test", "OrderServiceTest > totals PASSED", "BUILD SUCCESSFUL"].join("\n"),
  };
  if (s.result === "running") {
    logs.api = [
      "> Task :apiTest",
      "OrderApiTest > list_orders PASSED",
      "OrderApiTest > create_order PASSED",
      "SearchApiTest > search_by_name STARTED",
    ].join("\n");
    return { tests: [unit, api], logs };
  }
  if (s.broken) {
    Object.assign(api, { status: "finished", result: "runner_failed", detail: s.broken, durationMs: 1_000 });
    logs.api = ["> Task :apiTest", "/bin/sh: ./gradlew: Permission denied"].join("\n");
    return { tests: [unit, api], logs };
  }

  const failed = s.failures.length > 0;
  const out = ["> Task :apiTest", "OrderApiTest > list_orders PASSED", ...s.failures.map((f) => `${f.replace(".", " > ")} FAILED`)];
  out.push(failed ? "BUILD FAILED" : "BUILD SUCCESSFUL");
  const cases = s.failures.map((f, i): TestCase => {
    const [suite, name] = f.split(".");
    const message = "expected status 200 but was 502";
    const from = out.length + 1;
    out.push(
      `[redpact] failed case ${i + 1} of ${s.failures.length}: ${suite} > ${name}`,
      `${suite} > ${name} FAILED`,
      `    java.lang.AssertionError: ${message}`,
      "        at PaymentClient.capture(PaymentClient.kt:41)",
      `        at ${suite}.${name}(${suite}.kt:${30 + i * 12})`,
    );
    return { suite, name, status: "failed", durationMs: 2_400, message, log: { from, to: out.length }, state: "new_failure" };
  });
  logs.api = out.join("\n");
  Object.assign(api, {
    status: "finished",
    result: failed ? "failed" : "passed",
    exitCode: failed ? 1 : 0,
    durationMs: 128_000,
    // The seeds' failures pass on the base branch.
    state: failed ? "new_failure" : "healthy",
    runs: 1,
    caseCounts: { passed: 14, failed: cases.length, skipped: 0 },
    ...(failed ? { cases, newFailures: cases.length, baseFailures: 0 } : {}),
  });
  return { tests: [unit, api], logs };
}

// Base branch history, oldest first. The fourth commit merges an earlier
// branch so the graph shows a real merge.
const mainHistory: [string, string][] = [
  ["Initial order service", "dev"],
  ["Add user sign-up", "dev"],
  ["Add login", "dev"],
  ["Merge branch 'feat/login-rate-limit'", "dev"],
  ["Add product catalog", "dev"],
  ["Add payment client", "dev"],
  ["Add coupon table", "dev"],
  ["Bump Kotlin to 2.3", "dev"],
];
const mergedBranch: [string, string][] = [
  ["Rate limit login attempts", "claude"],
  ["Lock account after 5 failures", "claude"],
];

// Minutes ago for each base commit. The last four landed while agents worked,
// which is what leaves their branches behind.
const mainAgo = [2600, 2400, 2200, 2000, 300, 160, 110, 20];

// When the agent started: shortly before its first commit.
const startedAgo = (s: Seed) => s.minutesAgo + s.commits.length * 20 + 15;

// A worktree is based on the newest base commit older than its start.
function forkIndex(s: Seed): number {
  let k = 0;
  mainAgo.forEach((m, i) => {
    if (m > startedAgo(s)) {
      k = i;
    }
  });
  return k;
}

function headVerdict(s: Seed): VerdictState | null {
  if (s.result === "running" || !s.verdict) {
    return null;
  }
  return s.verdict.state === "stale" ? "ready" : s.verdict.state;
}

function baseGraph(): GraphCommit[] {
  const main: GraphCommit[] = mainHistory.map(([message, author], k) => ({
    sha: hash(900 + k),
    message,
    author,
    at: ago(mainAgo[k]),
    // No run ended on a base commit's code, so it has no verdict.
    verdict: null,
    parents: k === 0 ? [] : [hash(900 + k - 1)],
  }));
  const merged: GraphCommit[] = mergedBranch.map(([message, author], j) => ({
    sha: hash(950 + j),
    message,
    author,
    at: ago(2350 - j * 50),
    verdict: null,
    parents: [j === 0 ? main[1].sha : hash(950 + j - 1)],
  }));
  main[3].parents.push(merged[merged.length - 1].sha);
  return [...main, ...merged];
}

function seedData() {
  const checkouts: Checkout[] = [];
  const runs = new Map<string, Run>();
  const logs = new Map<string, string>();
  const graphs = new Map<string, Commit[]>();
  const reports = new Map<string, StoredReport>();
  const repoCommits = baseGraph();
  const mainHead = hash(900 + mainHistory.length - 1);
  const branches: GraphBranch[] = [{ name: "main", sha: mainHead, checkoutId: null }];
  const items: WorkItem[] = [];

  seeds.forEach((s, i) => {
    const id = "co-" + (i + 1);
    const forkAt = forkIndex(s);
    const behind = mainHistory.length - 1 - forkAt;
    const fork = hash(900 + forkAt);
    const chain: GraphCommit[] = s.commits.map(([message, author], j) => ({
      sha: hash(i * 10 + j),
      message,
      author,
      at: ago(s.minutesAgo + (s.commits.length - j) * 20),
      // A commit's verdict is that of the finished run on its code:
      // the seed's run tested the head. A stale verdict is how the checkout
      // reads a ready run after the base moved.
      verdict: j === s.commits.length - 1 ? headVerdict(s) : null,
      parents: [j === 0 ? fork : hash(i * 10 + j - 1)],
    }));
    repoCommits.push(...chain);
    branches.push({ name: s.branch, sha: chain[chain.length - 1].sha, checkoutId: id });
    const commits: Commit[] = chain.map(({ parents: _parents, ...c }) => c).toReversed();
    graphs.set(id, commits);

    const { tests, logs: testLogs } = buildTests(s);
    const runId = "run-" + (i + 1);
    const running = s.result === "running";
    const source = { commit: commits[0].sha, changes: "" };
    runs.set(runId, {
      id: runId,
      checkoutId: id,
      worktree: `/Users/dev/src/shop-api/.worktrees/${s.branch.replace("/", "-")}`,
      status: running ? "running" : "finished",
      result: running ? undefined : s.result === "failed" ? "failed" : "passed",
      verdict: s.verdict ?? { state: "unverified", reasons: ["not_run"] },
      startedAt: ago(s.minutesAgo + 3),
      finishedAt: running ? undefined : ago(s.minutesAgo),
      source: running ? { start: source } : { start: source, end: source },
      ...(s.conflicts ? { conflicts: s.conflicts } : {}),
      tests,
    });
    for (const [test, text] of Object.entries(testLogs)) {
      logs.set(`${runId}/${test}`, text);
    }

    // Every checkout has a report; one without a summary is an empty draft.
    const stored = s.report ? seedReport(s.report, s.summary, ago(s.minutesAgo + 5), s.sentBack ?? null, s.format) : emptyReport();
    reports.set(id, stored);
    const report = reportRef(id, stored);

    const w = work[s.branch];
    const failed = s.failures.length;
    const activity: WorkEvent[] = [
      { at: ago(startedAgo(s)), kind: "started" as const, label: `${w.agent} started in a new worktree` },
      ...chain.map((c) => ({ at: c.at, kind: "commit" as const, label: c.message })),
      s.result === "running"
        ? { at: ago(s.minutesAgo), kind: "test" as const, label: "api tests running" }
        : {
            at: ago(s.minutesAgo),
            kind: "test" as const,
            label: s.broken ? "api did not finish" : failed ? `api: ${failed} new failures` : "api: all passed",
            outcome: failed || s.broken ? ("failed" as const) : ("passed" as const),
          },
      ...w.events.map(([m, kind, label, outcome]) => ({ at: ago(m), kind, label, ...(outcome ? { outcome } : {}) })),
    ].toSorted((a, b) => Date.parse(a.at) - Date.parse(b.at));
    const updatedAt = activity[activity.length - 1].at;

    items.push({
      checkoutId: id,
      path: `~/work/shop-api/.worktrees/${s.branch.replace("/", "-")}`,
      branch: s.branch,
      base: "main",
      title: s.branch,
      agent: w.agent,
      agentState: w.working ? "working" : "idle",
      forkedFrom: fork,
      session: { state: sessions[s.branch][0], detail: sessions[s.branch][1], since: ago(sessions[s.branch][2]) },
      delivery: noDelivery(),
      forkedAt: activity[0].at,
      ahead: s.commits.length,
      behind,
      verdict: s.verdict,
      report,
      queuePosition: s.queue,
      files: w.files.map(([path, insertions, deletions]) => ({ path, insertions, deletions })),
      uncommitted: w.wip ? { files: w.wip[0], insertions: w.wip[1], deletions: w.wip[2], at: ago(w.wip[3]) } : null,
      activity,
      updatedAt,
    });

    checkouts.push({
      id,
      projectId: mockRepos[0].projectId,
      repoId: mockRepos[0].id,
      repo: "shop-api",
      branch: s.branch,
      base: "main",
      path: `~/work/shop-api/.worktrees/${s.branch.replace("/", "-")}`,
      ahead: s.commits.length,
      behind,
      verdict: s.verdict,
      report,
      queuePosition: s.queue,
      lastRunId: runId,
      // The mock's runs are all full runs, so the verdict comes from the last.
      lastFullRunId: s.verdict ? runId : null,
      updatedAt,
    });
  });

  repoCommits.sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
  // Teammates pushed two commits to origin/main since the last pull, and some
  // task branches were pushed (one is a commit behind its local branch).
  const teammates: GraphCommit[] = [
    { sha: hash(980), parents: [mainHead], message: "Export orders as CSV", author: "minji", at: ago(12), verdict: null },
    { sha: hash(981), parents: [hash(980)], message: "Fix VAT rounding on refunds", author: "sora", at: ago(6), verdict: null },
  ];
  repoCommits.push(...teammates);
  const pushed: Record<string, number> = {
    "feat/order-refund": 1,
    "fix/payment-timeout": 0,
    "chore/upgrade-spring": 0,
    "feat/coupon-api": 0,
  };
  const parentOf = new Map(repoCommits.map((c) => [c.sha, c.parents[0]]));
  const remotes: GraphBranch[] = [{ name: "origin/main", sha: hash(981), checkoutId: null, remote: true }];
  for (const b of branches) {
    const lag = pushed[b.name];
    if (lag !== undefined) {
      let at = b.sha;
      for (let k = 0; k < lag; k++) {
        at = parentOf.get(at)!;
      }
      remotes.push({ name: `origin/${b.name}`, sha: at, checkoutId: null, remote: true });
    }
  }
  repoCommits.sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
  const repo: RepoGraph = { repo: "shop-api", base: "main", fetchedAt: ago(5), commits: repoCommits, branches: [...branches, ...remotes] };
  const oldestFork = Math.min(...seeds.map(forkIndex));
  const board: WorkBoard = {
    repo: "shop-api",
    base: "main",
    baseCommits: mainHistory
      .map(([message], k) => ({ sha: hash(900 + k), message, at: ago(mainAgo[k]) }))
      .slice(oldestFork)
      .toReversed(),
    items,
  };
  // web has no settings yet; its own folder is the worktree it is set up in.
  const web = mockRepos.find((r) => r.name === "web")!;
  checkouts.push({
    id: "7e0c5a91d2b4",
    projectId: web.projectId,
    repoId: web.id,
    repo: web.name,
    branch: web.base,
    base: web.base,
    path: web.path,
    ahead: 0,
    behind: 0,
    verdict: null,
    report: null,
    queuePosition: null,
    lastRunId: null,
    lastFullRunId: null,
    updatedAt: ago(60 * 24),
  });
  return { checkouts, runs, logs, graphs, reports, repo, board };
}

// reportRef is a checkout's `report`: set once a summary was submitted.
function reportRef(checkoutId: string, r: StoredReport): ReportRef | null {
  return r.submittedAt ? { id: checkoutId, state: reportState(r), submittedAt: r.submittedAt } : null;
}

// Files every commit of the mock repository has, before any task changes it.
const baseFiles = [
  ".gitignore",
  "README.md",
  "build.gradle.kts",
  "settings.gradle.kts",
  "config/application.yml",
  "db/migration/V12__orders.sql",
  "src/auth/LoginService.kt",
  "src/catalog/ProductCatalog.kt",
  "src/config/SecurityConfig.kt",
  "src/orders/CheckoutService.kt",
  "src/orders/OrderController.kt",
  "src/payments/PaymentClient.kt",
  "src/test/support/TestSlices.kt",
  "src/users/UserRepository.kt",
];

// webSettings is what the mock setup agent proposes for web, with its e2e
// command.
function webSettings(e2e: string) {
  return {
    tests: {
      unit: { mode: "in-process", command: "npm test" },
      e2e: { mode: "out-of-process", uses: ["web"], command: e2e },
    },
    app: { build: "npm run build", command: "npm run preview -- --port $PORT", ready: { path: "/" } },
    default: ["unit", "e2e"],
  };
}

// stepMs is how long each step of the mock merge manager takes, so a person
// sees a delivery pass through its states; tests pass a short one and move a
// fake clock.
// mockRemote is the demo repository's origin.
const mockRemote = "git@github.com:acme/shop.git";

export function createMockClient({ stepMs = 1500 }: { stepMs?: number } = {}): Client {
  const db = seedData();
  const running = "main-d61dc2c";
  const updateView = (): UpdateView => ({
    current: running,
    latest: running,
    available: false,
    checkedAt: new Date().toISOString(),
    fromSource: false,
    updating: false,
  });
  const skills = mockSkills();

  // filesAt is the repository at a commit: the base files, plus the files a
  // task changed in this commit and the ones before it on its branch.
  const filesAt = (sha: string): Map<string, string[]> => {
    let checkoutId = sha.startsWith("wip:") ? sha.slice(4) : null;
    let upTo = Infinity;
    if (!checkoutId) {
      for (const [id, commits] of db.graphs) {
        const idx = commits.findIndex((c) => c.sha === sha);
        if (idx >= 0) {
          checkoutId = id;
          upTo = commits.length - 1 - idx;
        }
      }
    }
    const w = db.board.items.find((i) => i.checkoutId === checkoutId);
    const n = w ? (db.graphs.get(w.checkoutId)?.length ?? 1) : 1;
    const changes = (w?.files ?? []).map((f) => mockFileChange(f.path, f.insertions, f.deletions));
    const files = new Map<string, string[]>();
    for (const path of baseFiles) {
      // A file the task modifies starts out as that change's old side.
      files.set(path, changes.find((c) => c.path === path)?.old ?? mockFileChange(path, 14, 0).new!);
    }
    changes.forEach((c, k) => {
      if (k % n <= upTo) {
        if (c.new) {
          files.set(c.path, c.new);
        } else {
          files.delete(c.path);
        }
      }
    });
    return files;
  };
  const listeners = new Set<(e: RuntimeEvent) => void>();
  const emit = (e: RuntimeEvent) => listeners.forEach((l) => l(e));
  let runSeq = db.runs.size;
  let mergeSeq = 0;
  // Ask agents: their records, newest first, what each said,
  // and how to stop the ones still answering.
  // Agent times follow the clock, so a running one shows how long it has run.
  const seeded = seedAgentRuns((min) => new Date(Date.now() - min * 60_000).toISOString());
  const agents: AgentRecord[] = seeded.records;
  const outputs: Map<string, AgentItem[]> = seeded.outputs;
  const stops = new Map<string, () => void>();
  for (const rec of agents.filter((a) => a.state === "running")) {
    stops.set(rec.id, () => {
      Object.assign(rec, { state: "failed", endedAt: new Date().toISOString(), exitCode: null });
      stops.delete(rec.id);
      emit({ type: "agent.finished", at: rec.endedAt!, agentId: rec.id, checkoutId: rec.checkoutId, agent: clone(rec) });
    });
  }
  let agentSeq = 0;
  // Whether a setup token is stored; like the runtime, the mock keeps no
  // copy it could answer.
  let tokenStored = false;
  const signIn = () => ({ way: tokenStored ? ("token" as const) : ("login" as const), tokenStored });
  // A browser sign-in opens at once and finishes on any well-formed code.
  let login: AgentLogin = { status: "none", wantsCode: false };
  const mockLoginURL =
    "https://claude.com/cai/oauth/authorize?code=true&client_id=mock&response_type=code" +
    "&redirect_uri=https%3A%2F%2Fplatform.claude.com%2Foauth%2Fcode%2Fcallback&code_challenge=mock&state=mock";

  const clone = <T>(v: T): T => structuredClone(v);
  const checkout = (id: string) => {
    const c = db.checkouts.find((x) => x.id === id);
    if (!c) {
      throw new ApiError("not_found", 404);
    }
    return c;
  };
  const repo = (id: string) => {
    const r = mockRepos.find((x) => x.id === id);
    if (!r) {
      throw new ApiError("not_found", 404);
    }
    return r;
  };

  // report joins a checkout's stored report with its facts, worked out on
  // every read as the runtime does.
  const report = (checkoutId: string): Report => {
    const c = checkout(checkoutId);
    const stored = db.reports.get(checkoutId)!;
    const w = db.board.items.find((i) => i.checkoutId === checkoutId)!;
    const commits = db.graphs.get(checkoutId) ?? [];
    // The merge manager's runs are evidence for a delivery, not the worktree's verdict.
    const lastRun = [...db.runs.values()].findLast((r) => r.checkoutId === checkoutId && r.status === "finished" && r.purpose !== "merge");
    const { merge: _merge, ...rest } = stored;
    return clone({
      id: checkoutId,
      checkoutId,
      ...rest,
      state: reportState(stored),
      // A delivery stands only while the report's state comes from it.
      delivery: stored.merge ? w.delivery : noDelivery(),
      facts: {
        branch: c.branch,
        base: c.base,
        head: commits[0]?.sha ?? "",
        ahead: c.ahead,
        behind: c.behind,
        commits,
        files: {
          changed: w.files.length,
          insertions: w.files.reduce((n, f) => n + f.insertions, 0),
          deletions: w.files.reduce((n, f) => n + f.deletions, 0),
        },
        uncommitted: w.uncommitted !== null,
        verdict: lastRun ? c.verdict : null,
        runId: lastRun?.id ?? null,
        newFailures: (lastRun?.tests ?? []).filter((t) => t.state === "new_failure").map((t) => t.name),
        conflicts: lastRun?.conflicts ?? [],
      },
    });
  };
  // reportChanged puts the new state in the lists and tells subscribers.
  const reportChanged = (checkoutId: string): Report => {
    checkout(checkoutId).report = reportRef(checkoutId, db.reports.get(checkoutId)!);
    emit({ type: "report.updated", at: new Date().toISOString(), reportId: checkoutId, checkoutId });
    return report(checkoutId);
  };

  // The merge manager, as far as the screens can be clicked
  // through with: one delivery at a time, each step after stepMs. A seed's
  // conflicts are what its merge hits; uncommitted changes stay behind.
  type Job = { checkoutId: string; autoResolve: boolean; fix: boolean };
  const queue: Job[] = [];
  let working = false;
  const now = () => new Date().toISOString();
  const later = (fn: () => void) => void setTimeout(fn, stepMs);
  const itemOf = (checkoutId: string) => db.board.items.find((i) => i.checkoutId === checkoutId);

  // setDelivery records a change of a delivery, moves the report's state
  // with it and tells subscribers, as the runtime does on every change.
  const setDelivery = (checkoutId: string, change: Partial<Delivery>): Delivery => {
    const w = itemOf(checkoutId)!;
    const at = now();
    w.delivery = { ...w.delivery, ...change, at };
    const stored = db.reports.get(checkoutId)!;
    stored.merge = mergeFor(w.delivery.state);
    checkout(checkoutId).report = reportRef(checkoutId, stored);
    emit({ type: "merge.state", at, checkoutId, state: reportState(stored), delivery: clone(w.delivery) });
    emit({ type: "report.updated", at, reportId: checkoutId, checkoutId });
    return clone(w.delivery);
  };
  const next = () => {
    const job = working ? undefined : queue.shift();
    if (!job) {
      return;
    }
    working = true;
    later(() => (job.fix ? retest(job) : merge(job)));
  };
  const finish = (job: Job, change: Partial<Delivery>) => {
    setDelivery(job.checkoutId, change);
    working = false;
    next();
  };
  const merge = (job: Job) => {
    // A pull request is pushed and opened; GitHub is not part of the demo.
    if (itemOf(job.checkoutId)!.delivery.how === "pr") {
      setDelivery(job.checkoutId, { state: "pushing" });
      mergeSeq += 1;
      later(() => finish(job, { state: "pr_open", url: `https://github.com/acme/shop/pull/${40 + mergeSeq}` }));
      return;
    }
    setDelivery(job.checkoutId, { state: "merging" });
    later(() => {
      const w = itemOf(job.checkoutId)!;
      const conflicts = seeds.find((s) => s.branch === w.branch)?.conflicts ?? [];
      if (conflicts.length === 0) {
        land(job);
        return;
      }
      if (job.autoResolve) {
        mergeSeq += 1;
        setDelivery(job.checkoutId, { state: "resolving", conflicts, agentId: `merge-agent-${mergeSeq}` });
        later(() => retest(job));
        return;
      }
      // The conflict goes back to the worktree's agent as a change request.
      const into = w.delivery.into;
      conflictRequest(
        db.reports.get(job.checkoutId)!,
        `Merging into ${into} conflicts in ${conflicts.join(", ")}. Merge ${into} into this branch, resolve the conflicts, run the tests and report again.`,
        now(),
      );
      finish(job, { state: "conflict", reason: "conflict", conflicts });
    });
  };
  // retest: a delivery a merge agent resolved goes on to land.
  const retest = (job: Job) => {
    setDelivery(job.checkoutId, { state: "merging" });
    later(() => land(job));
  };
  // land commits the merge and moves the target branch to it; the merged
  // code is not tested again.
  const land = (job: Job) => {
    const w = itemOf(job.checkoutId)!;
    const target = db.repo.branches.find((b) => !b.remote && b.name === w.delivery.into)!;
    const at = now();
    mergeSeq += 1;
    const commit = hash(2000 + mergeSeq);
    const message = `Merge branch '${w.branch}' into ${target.name}`;
    db.repo.commits.unshift({ sha: commit, parents: [target.sha, w.delivery.head], message, author: "dev", at, verdict: "ready" });
    target.sha = commit;
    if (target.name === db.board.base) {
      db.board.baseCommits.unshift({ sha: commit, message, at });
    }
    // The target moved: every worktree based on it is one commit behind, and
    // the merged one has nothing left ahead.
    for (const other of db.checkouts.filter((o) => o.repoId === mockRepos[0].id && o.base === target.name)) {
      const merged = other.id === job.checkoutId;
      other.ahead = merged ? 0 : other.ahead;
      other.behind += 1;
      const board = itemOf(other.id)!;
      board.ahead = other.ahead;
      board.behind = other.behind;
    }
    finish(job, { state: "merged", commit });
  };

  // failureText is the text the runtime adds for chosen failed cases:
  // each case's name, state and message.
  const failureText = (f: FailureChoice): string => {
    const test = db.runs.get(f.run)?.tests.find((t) => t.name === f.test);
    if (!test || f.cases.length === 0 || f.cases.some((n) => !test.cases?.[n])) {
      throw new ApiError("invalid_request", 400);
    }
    const lines = [...new Set(f.cases)].map((n) => {
      const c = test.cases![n];
      const name = c.suite ? `${c.suite} > ${c.name}` : c.name;
      const state = c.state === "new_failure" ? "a new failure" : "fails on main too";
      return `- ${f.test}: ${name} (${state})${c.message ? `: ${c.message}` : ""}`;
    });
    return ["Fix these failed cases:", ...lines].join("\n");
  };
  // startAgent plays an agent's answer in steps, as events would bring it.
  const startAgent = (
    checkoutId: string,
    role: "ask" | "setup",
    session: string | undefined,
    text: string,
    reportVersion: number | undefined,
    steps: AgentItem[][],
  ): AgentRecord => {
    agentSeq += 1;
    const at = new Date().toISOString();
    const rec: AgentRecord = {
      id: `${role}-${agentSeq}`,
      checkoutId,
      role,
      cli: "claude",
      signIn: "login",
      state: "running",
      startedAt: at,
      endedAt: null,
      exitCode: null,
      session: session ?? `session-${agentSeq}`,
      message: text,
      ...(reportVersion === undefined ? {} : { reportVersion }),
    };
    agents.unshift(rec);
    outputs.set(rec.id, []);
    emit({ type: "agent.started", at, agentId: rec.id, checkoutId, agent: clone(rec) });
    const timers: ReturnType<typeof setTimeout>[] = [];
    const end = (state: AgentRecord["state"], exitCode: number | null) => {
      timers.forEach(clearTimeout);
      stops.delete(rec.id);
      Object.assign(rec, { state, exitCode, endedAt: new Date().toISOString() });
      emit({ type: "agent.finished", at: rec.endedAt!, agentId: rec.id, checkoutId, agent: clone(rec) });
    };
    steps.forEach((items, i) => {
      timers.push(
        setTimeout(
          () => {
            outputs.get(rec.id)!.push(...items);
            emit({ type: "agent.output", at: new Date().toISOString(), agentId: rec.id, checkoutId, items: clone(items) });
          },
          (stepMs / 2) * (i + 1),
        ),
      );
    });
    timers.push(setTimeout(() => end("exited", 0), (stepMs / 2) * (steps.length + 1)));
    stops.set(rec.id, () => end("failed", null));
    return clone(rec);
  };
  // The settings each worktree last checked and those written.
  const checked = new Map<string, { settings: string; state: SetupCheck["state"] }>();
  // Repositories whose settings were written here.
  const applied = new Set<string>();

  return {
    listCheckouts: async () => clone(db.checkouts),
    getCheckout: async (id) => clone(checkout(id)),
    getGraph: async (id) => clone(db.graphs.get(checkout(id).id) ?? []),
    // Only shop-api has history; the other repositories are empty.
    getRepoGraph: async (repoId) => {
      const r = repo(repoId);
      return r.name === db.repo.repo ? clone(db.repo) : { repo: r.name, base: r.base, commits: [], branches: [] };
    },
    // A task's files are spread over its commits, oldest commit first; base
    // commits and working changes get small generated changes.
    getCommitChanges: async (repoId, sha) => {
      repo(repoId);
      const wipOf = sha.startsWith("wip:") ? sha.slice(4) : null;
      if (wipOf) {
        const w = db.board.items.find((i) => i.checkoutId === wipOf);
        const u = w?.uncommitted;
        if (!w || !u) {
          return [];
        }
        const share = (x: number, k: number) => Math.floor(x / u.files) + (k < x % u.files ? 1 : 0);
        return w.files.slice(0, u.files).map((f, k) => mockFileChange(f.path, Math.max(1, share(u.insertions, k)), share(u.deletions, k)));
      }
      for (const [checkoutId, commits] of db.graphs) {
        const idx = commits.findIndex((c) => c.sha === sha);
        if (idx >= 0) {
          const oldestFirst = commits.length - 1 - idx;
          const w = db.board.items.find((i) => i.checkoutId === checkoutId)!;
          return w.files.filter((_, k) => k % commits.length === oldestFirst).map((f) => mockFileChange(f.path, f.insertions, f.deletions));
        }
      }
      const c = db.repo.commits.find((x) => x.sha === sha);
      if (!c) {
        throw new ApiError("not_found", 404);
      }
      const slug = c.message
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, "_")
        .replace(/^_|_$/g, "");
      return [mockFileChange(`src/app/${slug}.kt`, 6, 1)];
    },
    getTree: async (repoId, sha) => (repo(repoId), [...filesAt(sha).keys()].toSorted()),
    getFile: async (repoId, sha, path) => (repo(repoId), filesAt(sha).get(path) ?? null),
    getChanges: async (checkoutId) => {
      const w = db.board.items.find((i) => i.checkoutId === checkoutId);
      if (!w) {
        throw new ApiError("not_found", 404);
      }
      return w.files.map((f) => mockFileChange(f.path, f.insertions, f.deletions));
    },
    getWork: async () => {
      // Report state and queue position change through the API, so read them live.
      const board = clone(db.board);
      for (const w of board.items) {
        const c = checkout(w.checkoutId);
        w.report = c.report;
        w.queuePosition = c.queuePosition;
      }
      return board;
    },
    listRuns: async (id) => clone([...db.runs.values()].filter((r) => r.checkoutId === id).toReversed()),
    getRun: async (id) => {
      const r = db.runs.get(id);
      if (!r) {
        throw new ApiError("not_found", 404);
      }
      return clone(r);
    },

    // An accepted delivery is queued; the merge manager above takes it from
    // there. Refusals are the merge manager's.
    async deliver(checkoutId, version, how, into, autoResolve = true, remote) {
      const w = itemOf(checkoutId);
      if (!w) {
        throw new ApiError("not_found", 404);
      }
      if (how === "pr" && remote !== mockRemote) {
        throw new ApiError("remote_changed", 409);
      }
      if (mergeFor(w.delivery.state) === "merging") {
        throw new ApiError("already_delivering", 409);
      }
      // Asking to deliver is the decision on the version the person read.
      checkMerge(db.reports.get(checkoutId)!, version);
      if (into === w.branch || (how === "merge" && !db.repo.branches.some((b) => !b.remote && b.name === into))) {
        throw new ApiError("invalid_request", 400);
      }
      w.delivery = noDelivery();
      const queued = setDelivery(checkoutId, { state: "queued", how, into, head: db.graphs.get(checkoutId)?.[0]?.sha ?? "" });
      queue.push({ checkoutId, autoResolve, fix: false });
      next();
      return queued;
    },

    // The demo repository's origin is on GitHub, and gh is signed in.
    async getDeliveryOptions(checkoutId) {
      if (!itemOf(checkoutId)) {
        throw new ApiError("not_found", 404);
      }
      return { how: "merge", pr: { available: true, reason: "", remote: mockRemote } };
    },

    // An ask agent "answers" in a few steps: there is no CLI behind the mock.
    async ask(checkoutId, message, session) {
      const c = checkout(checkoutId);
      const text = message.trim();
      if (text === "" || text.length > 8000) {
        throw new ApiError("invalid_request", 400);
      }
      const own = session ? agents.find((a) => a.role === "ask" && a.checkoutId === checkoutId && a.session === session) : undefined;
      if (session && !own) {
        throw new ApiError("invalid_request", 400);
      }
      const stored = db.reports.get(checkoutId);
      if (!session && !stored?.summary) {
        throw new ApiError("no_report", 409);
      }
      if (agents.some((a) => a.checkoutId === checkoutId && a.state === "running")) {
        throw new ApiError("agent_running", 409);
      }
      const version = own ? own.reportVersion! : stored!.version;
      return startAgent(checkoutId, "ask", session, text, version, [
        [{ kind: "tool", tool: "Bash", text: "git log --oneline -5" }],
        [{ kind: "tool", tool: "Read", text: `${c.path}/README.md` }],
        [
          {
            kind: "text",
            text: `This is the demo runtime, so no agent read \`${c.branch}\`. Against a real runtime the claude CLI answers here, checking the summary of version ${version} against the worktree's code and its last run.`,
          },
        ],
      ]);
    },

    // A setup agent reads web and proposes settings. Its first
    // proposal leaves Playwright on its own port, so the check fails; sent
    // the result, it proposes settings that pass.
    async askSetup(checkoutId, message, session) {
      checkout(checkoutId);
      const text = message.trim();
      if (text === "" || text.length > 8000) {
        throw new ApiError("invalid_request", 400);
      }
      if (session && !agents.some((a) => a.role === "setup" && a.checkoutId === checkoutId && a.session === session)) {
        throw new ApiError("invalid_request", 400);
      }
      if (agents.some((a) => a.checkoutId === checkoutId && a.state === "running")) {
        throw new ApiError("agent_running", 409);
      }
      const fix = text.startsWith("Check of proposal");
      const block = (settings: object) => "```redpact-settings\n" + JSON.stringify(settings, null, 2) + "\n```";
      const steps: AgentItem[][] = fix
        ? [
            [{ kind: "tool", tool: "Read", text: "playwright.config.ts" }],
            [
              {
                kind: "text",
                text: `playwright.config.ts reads BASE_URL and falls back to port 5173. Redpact gives the test the app's address as WEB_URL, so this proposal passes it on:\n\n${block(webSettings("BASE_URL=$WEB_URL npx playwright test"))}`,
              },
            ],
          ]
        : [
            [{ kind: "tool", tool: "Read", text: "package.json" }],
            [{ kind: "tool", tool: "Read", text: "playwright.config.ts" }],
            [{ kind: "tool", tool: "Read", text: ".github/workflows/ci.yml" }],
            [{ kind: "tool", tool: "Bash", text: "redpact setup scan" }],
            [
              {
                kind: "text",
                text: `web has Vitest unit tests and Playwright tests that open the built app in a browser. Playwright needs the app running, so e2e is out-of-process: Redpact builds and starts the app, and the tests reach it from outside.\n\n${block(webSettings("npx playwright test"))}`,
              },
            ],
          ];
      return startAgent(checkoutId, "setup", session, text, undefined, steps);
    },
    async checkSetup(checkoutId, settings) {
      checkout(checkoutId);
      let parsed: { tests?: Record<string, { command?: string }> };
      try {
        parsed = JSON.parse(settings);
      } catch {
        throw new ApiError("settings_invalid", 400);
      }
      if (!parsed.tests || typeof parsed.tests !== "object" || Array.isArray(parsed.tests)) {
        throw new ApiError("settings_invalid", 400);
      }
      await new Promise((r) => setTimeout(r, stepMs));
      const tests = Object.entries(parsed.tests).map(([name, t]) => {
        const command = t.command ?? "";
        // Playwright without the app's address knocks on its own port.
        if (command.includes("playwright") && !command.includes("$WEB_URL")) {
          return {
            name,
            command,
            result: "failed",
            exitCode: 1,
            logTail:
              "Running 18 tests using 4 workers\nError: page.goto: net::ERR_CONNECTION_REFUSED at http://localhost:5173/\n    at tests/checkout.spec.ts:9:14\n18 failed",
          };
        }
        return { name, command, result: "passed", exitCode: 0, logTail: "Test Files  12 passed (12)" };
      });
      const state: SetupCheck["state"] = tests.every((t) => t.result === "passed") ? "passed" : "failing";
      checked.set(checkoutId, { settings, state });
      return { state, tests, warnings: [] };
    },
    async applySetup(checkoutId, settings, acceptFailed, replace) {
      const c = checkout(checkoutId);
      const last = checked.get(checkoutId);
      if (last?.settings !== settings) {
        throw new ApiError("not_checked", 409);
      }
      if (last.state !== "passed" && !acceptFailed) {
        throw new ApiError("check_failed", 409);
      }
      const had = c.repo !== "web" || applied.has(c.repoId);
      if (had && !replace) {
        throw new ApiError("settings_exist", 409);
      }
      applied.add(c.repoId);
      return { path: `${c.path}/.redpact/settings.json`, action: had ? "replaced" : "created" };
    },
    listAgents: async (checkoutId) => clone(agents.filter((a) => a.checkoutId === checkoutId)),
    async getAgentOutput(agentId) {
      const out = outputs.get(agentId);
      if (!out) {
        throw new ApiError("not_found", 404);
      }
      return clone(out);
    },
    async stopAgent(agentId) {
      const stop = stops.get(agentId);
      if (!stop) {
        throw new ApiError(outputs.has(agentId) ? "not_running" : "not_found", outputs.has(agentId) ? 409 : 404);
      }
      stop();
    },
    getAgentSignIn: async () => signIn(),
    // The mock's CLI is installed but not logged in, so a stored token is
    // what makes agents ready.
    checkAgentSignIn: async () => ({ ...signIn(), cli: { installed: true, loggedIn: false }, ready: tokenStored }),
    getEnvironment: async () => clone(mockEnvironment),
    async addCheckout(dir) {
      const found = db.checkouts.find((c) => c.path === dir.trim());
      if (!found) {
        throw new ApiError("not_repository", 400);
      }
      return clone(found);
    },
    async removeCheckout(checkoutId) {
      const at = db.checkouts.findIndex((c) => c.id === checkoutId);
      if (at < 0) {
        throw new ApiError("not_added", 404);
      }
      if (db.checkouts[at].lastRunId) {
        throw new ApiError("has_runs", 409);
      }
      db.checkouts.splice(at, 1);
    },
    async storeAgentToken(token) {
      if (!validToken(token)) {
        throw new ApiError("invalid_token", 400);
      }
      tokenStored = true;
      return signIn();
    },
    async clearAgentToken() {
      tokenStored = false;
      return signIn();
    },
    getAgentLogin: async () => ({ ...login }),
    async startAgentLogin() {
      login = { status: "open", url: mockLoginURL, wantsCode: true };
      return { ...login };
    },
    async submitAgentLoginCode(code) {
      if (login.status !== "open") {
        throw new ApiError("no_login", 409);
      }
      if (!/^[A-Za-z0-9._~#-]{1,2048}$/.test(code)) {
        throw new ApiError("invalid_code", 400);
      }
      tokenStored = true;
      login = { status: "done", wantsCode: false };
      return { ...login };
    },
    async cancelAgentLogin() {
      if (login.status === "open" || login.status === "starting" || login.status === "finishing") {
        login = { status: "canceled", wantsCode: false };
      }
      return { ...login };
    },
    getAgentLimits: async () => clone(mockAgentLimits),

    // A merge agent takes the conflict or the broken tests the delivery
    // stopped on; its state
    // travels with the delivery, not with the worktree's agent fields.
    async spawnFix(checkoutId) {
      const w = itemOf(checkoutId);
      if (!w) {
        throw new ApiError("not_found", 404);
      }
      if (w.delivery.state !== "conflict" && w.delivery.reason !== "tests_failed") {
        throw new ApiError("no_conflict", 409);
      }
      mergeSeq += 1;
      const resolving = setDelivery(checkoutId, { state: "resolving", reason: "", agentId: `merge-agent-${mergeSeq}` });
      queue.push({ checkoutId, autoResolve: false, fix: true });
      next();
      return resolving;
    },

    async retest(checkoutId) {
      const c = checkout(checkoutId);
      const prev = c.lastRunId ? db.runs.get(c.lastRunId) : undefined;
      runSeq += 1;
      // A new run waits for its turn; its tests are those of the last run.
      const run: Run = {
        id: "run-" + runSeq,
        checkoutId,
        worktree: c.path,
        status: "queued",
        verdict: { state: "unverified", reasons: ["not_run"] },
        startedAt: new Date().toISOString(),
        tests: (prev?.tests ?? []).map((t) => ({
          name: t.name,
          mode: t.mode,
          command: t.command,
          status: "queued",
        })),
      };
      db.runs.set(run.id, run);
      c.lastRunId = run.id;
      // Its place among all waiting runs, unless one already waits.
      if (c.queuePosition === null) {
        c.queuePosition = db.checkouts.filter((o) => o.queuePosition !== null).length + 1;
        const item = db.board.items.find((i) => i.checkoutId === checkoutId);
        if (item) {
          item.queuePosition = c.queuePosition;
        }
      }
      emit({ type: "run.queued", at: new Date().toISOString(), runId: run.id, checkoutId });
      return clone(run);
    },

    getReport: async (checkoutId) => report(checkoutId),
    async requestChanges(checkoutId, body, failures) {
      checkout(checkoutId);
      const text = failures ? [body.trim(), failureText(failures)].filter(Boolean).join("\n\n") : body;
      requestChanges(db.reports.get(checkoutId)!, text, new Date().toISOString());
      return reportChanged(checkoutId);
    },
    // The mock keeps no heads per version: a version's code is the newest
    // commit and the files it touched.
    async getVersionDiff(checkoutId, version) {
      checkout(checkoutId);
      const stored = db.reports.get(checkoutId)!;
      if (version < 1 || version > stored.version) {
        throw new ApiError("unknown_version", 404);
      }
      if (version === 1) {
        throw new ApiError("first_version", 422);
      }
      const commits = (db.graphs.get(checkoutId) ?? []).slice(0, 1);
      const files = (itemOf(checkoutId)?.files ?? []).slice(0, 1).map((f) => ({ ...f, binary: false }));
      const at = stored.submittedAt ?? now();
      const point = (v: number, head: string) => ({ version: v, head, base: db.board.baseCommits[0]?.sha ?? "", submittedAt: at });
      return clone({
        reportId: checkoutId,
        version,
        from: point(version - 1, commits[0]?.sha ?? ""),
        to: point(version, commits[0]?.sha ?? ""),
        rewritten: false,
        commits,
        commitsTruncated: false,
        files: files.map((f) => ({ path: f.path, insertions: f.insertions, deletions: f.deletions, binary: false })),
        filesTruncated: false,
        totals: {
          changed: files.length,
          insertions: files.reduce((n, f) => n + f.insertions, 0),
          deletions: files.reduce((n, f) => n + f.deletions, 0),
        },
        base: null,
        changeRequests: stored.changeRequests.filter((c) => !c.open && c.id < version),
      });
    },

    listProjects: async () => clone({ projects: mockProjects, repos: mockRepos }),
    // The mock has no folders to show.
    reveal: async (checkoutId) => void checkout(checkoutId),
    // Every repository is set up but web, which has no settings yet.
    getTests: async (repoId) => {
      if (repo(repoId).name === "web" && !applied.has(repoId)) {
        return { found: false, valid: false, tests: [], warnings: [] };
      }
      const name = repo(repoId).name;
      return {
        found: true,
        valid: true,
        tests: [
          {
            name: "api",
            mode: "out-of-process",
            command: "./gradlew apiTest",
            timeout: "30m0s",
            default: true,
            paths: ["src/**", "build.gradle.kts"],
            uses: ["app", "postgres", "redis", "llm=mock"],
            results: { format: "junit", path: "build/test-results/apiTest/*.xml" },
            env: { passthrough: ["JAVA_TOOL_OPTIONS"] },
          },
          {
            name: "lint",
            mode: "in-process",
            command: "./gradlew ktlintCheck",
            timeout: "10m0s",
            default: false,
            paths: ["**/*.kt", "**/*.kts"],
          },
          {
            name: "unit",
            mode: "in-process",
            command: "./gradlew test",
            timeout: "30m0s",
            default: true,
            changeCommand: "./gradlew test --tests-changed $REDPACT_BASE",
            paths: ["src/**"],
            results: { format: "junit", path: "build/test-results/test/*.xml" },
            env: { set: { SPRING_PROFILES_ACTIVE: "test" } },
          },
        ],
        warnings: [],
        app: {
          build: "./gradlew bootJar",
          command: `java -jar build/libs/${name}.jar`,
          env: { SERVER_PORT: "{port}", SPRING_PROFILES_ACTIVE: "it" },
          readyPath: "/actuator/health",
          readyTimeout: "1m0s",
        },
        workspace: { image: "eclipse-temurin:21-jdk", cache: ["/root/.gradle"], include: [".env.test"], docker: true },
        report: { language: "ko", style: ".redpact/report-style.md" },
      };
    },
    getLocalValues: async (repoId) => (repo(repoId).name === "shop-api" ? ["DATABASE_URL", "OPENAI_API_KEY"] : []),
    getMachine: async () => ({
      port: 23357,
      portFixed: false,
      dockerHost: "unix:///var/run/docker.sock",
      secrets: tokenStored ? ["CLAUDE_CODE_OAUTH_TOKEN"] : [],
      report: { format: "html" },
    }),
    getHealth: async () => ({ version: running }),
    getUpdate: async () => updateView(),
    applyUpdate: async () => {
      // Nothing newer is published to the sample.
      return updateView();
    },
    getRunLog: async (runId, test) => {
      const log = db.logs.get(`${runId}/${test}`);
      if (log === undefined) {
        throw new ApiError("not_found", 404);
      }
      return log;
    },
    getInbox: async (projectId) => {
      const project = mockProjects.find((p) => p.id === projectId);
      if (!project) {
        throw new ApiError("not_found", 404);
      }
      // Only the repository with worktrees has work.
      const owner = mockRepos.find((r) => project.repoIds.includes(r.id) && r.name === db.repo.repo);
      const items = clone(db.board.items).map((w) => {
        const c = checkout(w.checkoutId);
        return { ...w, report: c.report, queuePosition: c.queuePosition };
      });
      return mockInbox(projectId, owner, items, (id) => {
        const last = checkout(id).lastRunId;
        return last ? clone(db.runs.get(last)) : undefined;
      });
    },
    getStack: async (projectId) => {
      const s = mockStacks.find((x) => x.projectId === projectId);
      if (!s) {
        throw new ApiError("not_found", 404);
      }
      return clone(s);
    },
    listSkills: async (projectId) => skills.list(projectId),
    installSkill: async (req) => skills.install(req),
    getDiagram: async (projectId) => {
      const d = mockDiagramPages[projectId];
      if (!d) {
        return null;
      }
      return {
        projectId,
        updatedAt: d.updatedAt,
        bytes: new TextEncoder().encode(d.page).length,
        url: "data:text/html;charset=utf-8," + encodeURIComponent(d.page),
      };
    },

    subscribe(onEvent) {
      listeners.add(onEvent);
      return () => listeners.delete(onEvent);
    },
  };
}
