import type {
  AgentItem,
  AgentLimits,
  AgentLogin,
  AgentRecord,
  AgentSignIn,
  AgentSignInCheck,
  Checkout,
  Delivery,
  DeliveryOptions,
  Diagram,
  Environment,
  FileChange,
  Health,
  MachineSettings,
  Inbox,
  Project,
  Repo,
  RepoGraph,
  Report,
  RepoTests,
  Run,
  RuntimeEvent,
  SetupCheck,
  SkillInstall,
  SkillInstallRequest,
  SkillsOverview,
  Stack,
  UpdateView,
  WorkBoard,
} from "./types";

// Failed cases of one test of a checkout's run, by their index in the test's
// cases.
export interface FailureChoice {
  run: string;
  test: string;
  cases: number[];
}

// Client is the web's view of the runtime API (internal/api on
// main). Calls marked "draft" have a route whose answer is still partial:
// fields a later milestone fills hold their empty values.
export interface Client {
  listCheckouts(): Promise<Checkout[]>;
  getCheckout(id: string): Promise<Checkout>;
  // A repository's history; `repo` is the repository id.
  getRepoGraph(repo: string): Promise<RepoGraph>;
  // A repository's agent worktrees as tasks against its base branch.
  getWork(repo: string): Promise<WorkBoard>;
  // Files changed between the merge base and the branch head.
  getChanges(checkoutId: string): Promise<FileChange[]>;
  // Files one commit changed against its first parent. "wip:<checkout>" asks
  // for a worktree's uncommitted changes.
  getCommitChanges(repo: string, sha: string): Promise<FileChange[]>;
  // Every file path in the repository at a commit, and one file's lines.
  // "wip:<checkout>" reads the worktree as it is now.
  getTree(repo: string, sha: string): Promise<string[]>;
  getFile(repo: string, sha: string, path: string): Promise<string[] | null>;
  getRun(id: string): Promise<Run>;
  retest(checkoutId: string): Promise<Run>;
  // A checkout's work report; its id is the checkout's. A checkout
  // without a summary answers a draft at version 0.
  getReport(checkoutId: string): Promise<Report>;
  // Ask the agent for changes; an empty body is refused (400). `failures`
  // adds a text the runtime builds from those failed cases, after the body.
  requestChanges(checkoutId: string, body: string, failures?: FailureChoice): Promise<Report>;
  // Ask the merge manager to land a worktree's branch on the local branch
  // `into`, or to push it and open a pull request on origin's `into`:
  // the person's decision on the report `version` they read.
  // Answers the queued delivery. Refused with not_reviewable,
  // version_mismatch, already_delivering, pr_unavailable or remote_changed
  // (409) and invalid_request (400). autoResolve sends a conflict straight
  // to a merge agent instead of back to the worktree's agent; a local
  // merge only, as a pull request's branch is merged by its own agent. A pull
  // request names origin's URL as the person confirmed it in `remote`.
  deliver(
    checkoutId: string,
    version: number,
    how: "merge" | "pr",
    into: string,
    autoResolve?: boolean,
    remote?: string,
  ): Promise<Delivery>;
  // Which ways of delivering the worktree's work can be offered.
  getDeliveryOptions(checkoutId: string): Promise<DeliveryOptions>;
  // Start a merge agent on a delivery that stopped on a conflict;
  // answers the delivery, now resolving. Refused with no_conflict (409) and
  // the agent launch errors agent_running and not_supported.
  spawnFix(checkoutId: string): Promise<Delivery>;
  // Ask an ask agent about a worktree; without session a
  // conversation starts, with it the question follows that conversation.
  // Answers at once with the agent's record; its answer arrives as events.
  ask(checkoutId: string, message: string, session?: string): Promise<AgentRecord>;
  // Ask a setup agent about setting a worktree up, as ask does.
  askSetup(checkoutId: string, message: string, session?: string): Promise<AgentRecord>;
  // Run every test of proposed settings once in the worktree; answers
  // when they end. Refused with settings_invalid or not_supported (400).
  checkSetup(checkoutId: string, settings: string): Promise<SetupCheck>;
  // Write checked settings to .redpact/settings.json. Refused with
  // not_checked, check_failed or settings_exist (409).
  applySetup(checkoutId: string, settings: string, acceptFailed: boolean, replace: boolean): Promise<{ path: string; action: string }>;
  // The agents Redpact started for a worktree, newest first.
  listAgents(checkoutId: string): Promise<AgentRecord[]>;
  // What an agent said and did so far.
  getAgentOutput(agentId: string): Promise<AgentItem[]>;
  stopAgent(agentId: string): Promise<void>;
  // How agents sign in to Claude. Storing checks only the token's
  // shape and answers the new state, never the token: refused with
  // invalid_token (400), or config_error (500) when config.json cannot be
  // read or written.
  getAgentSignIn(): Promise<AgentSignIn>;
  // Also asks the CLI whether it is logged in, which takes a few seconds.
  checkAgentSignIn(): Promise<AgentSignInCheck>;
  storeAgentToken(token: string): Promise<AgentSignIn>;
  clearAgentToken(): Promise<AgentSignIn>;
  getAgentLogin(): Promise<AgentLogin>;
  startAgentLogin(): Promise<AgentLogin>;
  submitAgentLoginCode(code: string): Promise<AgentLogin>;
  cancelAgentLogin(): Promise<AgentLogin>;
  // The fixed limits of every agent role.
  getAgentLimits(): Promise<AgentLimits>;
  // One test's log of a run, as plain text.
  getRunLog(runId: string, test: string): Promise<string>;
  // Show the worktree's folder in the file manager of the runtime's machine.
  reveal(checkoutId: string): Promise<void>;
  // The tests a repository declares in .redpact/settings.json.
  getTests(repo: string): Promise<RepoTests>;
  // The names of a repository's local values; never their values.
  getLocalValues(repo: string): Promise<string[]>;
  getMachine(): Promise<MachineSettings>;
  getHealth(): Promise<Health>;
  getUpdate(): Promise<UpdateView>;
  // Asks for the newest release now instead of waiting for the daily check.
  checkUpdate(): Promise<UpdateView>;
  // Installs the newest build; the runtime restarts on it after its runs.
  applyUpdate(): Promise<UpdateView>;
  // The machine's tools and Docker engine; fresh skips the cached answer.
  getEnvironment(fresh: boolean): Promise<Environment>;
  // Adds the worktree that holds dir (absolute, or under ~), so its
  // repository shows before its first run: refused with
  // not_repository (400).
  addCheckout(dir: string): Promise<Checkout>;
  // Forgets a worktree added by path that no run named: refused with
  // not_added (404) or has_runs (409).
  removeCheckout(checkoutId: string): Promise<void>;
  // Known projects and repositories (one project per repository until M2),
  // and one project's dependency stack (no services yet).
  listProjects(): Promise<{ projects: Project[]; repos: Repo[] }>;
  getStack(projectId: string): Promise<Stack>;
  // The review inbox: every checkout of a project's repositories, grouped
  // by what it needs from a person.
  getInbox(projectId: string): Promise<Inbox>;
  // Each agent's connector skill in user scope and in each project repository.
  // An empty project lists user scope only. An unknown project is not_found (404).
  listSkills(projectId?: string): Promise<SkillsOverview>;
  // Run `redpact skills install` for one target. Refused with
  // skill_conflict (409) when a file Redpact did not write is in the way,
  // which is never overwritten; not_supported (501) for unknown targets;
  // invalid_request (400); not_found (404); no_worktree (422).
  installSkill(req: SkillInstallRequest): Promise<SkillInstall>;
  // A project's architecture diagram, or null when no agent drew one.
  getDiagram(projectId: string): Promise<Diagram | null>;
  subscribe(onEvent: (e: RuntimeEvent) => void): () => void;
}

export class ApiError extends Error {
  constructor(
    readonly code: string,
    readonly status: number,
  ) {
    super(code);
  }
}

export function createHttpClient(base = ""): Client {
  const events = sharedEvents(base + "/api/v1/events");
  async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
    const res = await fetch(base + path, {
      method,
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    if (!res.ok) {
      const err = (await res.json().catch(() => ({}))) as { error?: { code?: string } };
      throw new ApiError(err.error?.code ?? "http_" + res.status, res.status);
    }
    return (await res.json()) as T;
  }
  const id = encodeURIComponent;
  // A file path keeps its slashes; each name in it is escaped.
  const segments = (path: string) => path.split("/").map(id).join("/");
  // A commit lives under its repository; "wip:<checkout>" is not a commit
  // but a worktree as it is now, which lives under its checkout.
  const at = (r: string, sha: string) =>
    sha.startsWith("wip:") ? `/api/v1/checkouts/${id(sha.slice(4))}` : `/api/v1/repos/${id(r)}/commits/${id(sha)}`;

  return {
    listCheckouts: () => call("GET", "/api/v1/checkouts"),
    getCheckout: (c) => call("GET", `/api/v1/checkouts/${id(c)}`),
    getRepoGraph: (r) => call("GET", `/api/v1/repos/${id(r)}/graph`),
    getWork: async (r) => {
      const board = await call<WorkBoard>("GET", `/api/v1/repos/${id(r)}/work`);
      return { ...board, items: (board.items ?? []).map((w) => ({ ...w, delivery: wholeDelivery(w.delivery) })) };
    },
    // The runtime wraps capped lists with `truncated`; screens take the list.
    getChanges: async (c) => (await call<{ files: FileChange[] }>("GET", `/api/v1/checkouts/${id(c)}/changes`)).files,
    getCommitChanges: async (r, sha) => (await call<{ files: FileChange[] }>("GET", `${at(r, sha)}/changes`)).files,
    getTree: async (r, sha) => (await call<{ paths: string[] }>("GET", `${at(r, sha)}/tree`)).paths,
    getFile: async (r, sha, path) => {
      try {
        return (await call<{ lines: string[] }>("GET", `${at(r, sha)}/files/${segments(path)}`)).lines;
      } catch (e) {
        // A file missing at that commit is an answer, not a failure.
        if (e instanceof ApiError && e.code === "not_found") {
          return null;
        }
        throw e;
      }
    },
    getRun: (r) => call("GET", `/api/v1/runs/${id(r)}`),
    retest: (c) => call("POST", `/api/v1/checkouts/${id(c)}:retest`),
    getReport: async (c) => whole(await call("GET", `/api/v1/reports/${id(c)}`)),
    requestChanges: async (c, body, failures) =>
      whole(await call("POST", `/api/v1/reports/${id(c)}/changeRequests`, failures ? { body, failures } : { body })),
    deliver: async (c, version, how, into, autoResolve = true, remote) =>
      wholeDelivery(
        await call(
          "POST",
          `/api/v1/checkouts/${id(c)}:deliver`,
          remote ? { version, how, into, autoResolve, remote } : { version, how, into, autoResolve },
        ),
      ),
    getDeliveryOptions: (c) => call("GET", `/api/v1/checkouts/${id(c)}/deliveryOptions`),
    spawnFix: async (c) => wholeDelivery(await call("POST", `/api/v1/checkouts/${id(c)}:fix`, {})),
    ask: (c, message, session) => call("POST", `/api/v1/checkouts/${id(c)}/questions`, session ? { message, session } : { message }),
    askSetup: (c, message, session) =>
      call("POST", `/api/v1/checkouts/${id(c)}/setupQuestions`, session ? { message, session } : { message }),
    checkSetup: (c, settings) => call("POST", `/api/v1/checkouts/${id(c)}:checkSettings`, { settings }),
    applySetup: (c, settings, acceptFailed, replace) =>
      call("POST", `/api/v1/checkouts/${id(c)}:applySettings`, { settings, acceptFailed, replace }),
    listAgents: (c) => call("GET", `/api/v1/agents?checkout=${id(c)}`),
    getAgentOutput: (a) => call("GET", `/api/v1/agents/${id(a)}/output`),
    stopAgent: async (a) => {
      await call("POST", `/api/v1/agents/${id(a)}:stop`, {});
    },
    getAgentSignIn: () => call("GET", "/api/v1/agentSignIn"),
    checkAgentSignIn: () => call("GET", "/api/v1/agentSignIn:check"),
    storeAgentToken: (token) => call("PUT", "/api/v1/agentSignIn/token", { token }),
    clearAgentToken: () => call("DELETE", "/api/v1/agentSignIn/token"),
    getAgentLogin: () => call("GET", "/api/v1/agentSignIn/login"),
    startAgentLogin: () => call("POST", "/api/v1/agentSignIn/login"),
    submitAgentLoginCode: (code) => call("POST", "/api/v1/agentSignIn/login:submitCode", { code }),
    cancelAgentLogin: () => call("DELETE", "/api/v1/agentSignIn/login"),
    getAgentLimits: () => call("GET", "/api/v1/agentLimits"),
    getRunLog: async (r, test) => {
      const res = await fetch(`${base}/api/v1/runs/${id(r)}/logs/${id(test)}`);
      if (!res.ok) {
        throw new ApiError("http_" + res.status, res.status);
      }
      return res.text();
    },
    reveal: async (c) => {
      await call("POST", `/api/v1/checkouts/${id(c)}:reveal`, {});
    },
    getTests: (r) => call("GET", `/api/v1/repos/${id(r)}/tests`),
    getLocalValues: async (r) => (await call<{ names: string[] }>("GET", `/api/v1/repos/${id(r)}/localValues`)).names,
    getMachine: () => call("GET", "/api/v1/machineSettings"),
    getHealth: () => call("GET", "/api/v1/runtime"),
    getUpdate: () => call("GET", "/api/v1/runtime/update"),
    checkUpdate: () => call("POST", "/api/v1/runtime/update:check", {}),
    applyUpdate: () => call("POST", "/api/v1/runtime:update", {}),
    getEnvironment: (fresh) => call("GET", fresh ? "/api/v1/environment?fresh=true" : "/api/v1/environment"),
    addCheckout: (dir) => call("POST", "/api/v1/checkouts", { dir }),
    removeCheckout: async (c) => {
      await call("DELETE", `/api/v1/checkouts/${id(c)}`);
    },
    listProjects: async () => {
      const [projects, repos] = await Promise.all([call<Project[]>("GET", "/api/v1/projects"), call<Repo[]>("GET", "/api/v1/repos")]);
      return { projects, repos };
    },
    getStack: (p) => call("GET", `/api/v1/projects/${id(p)}/stack`),
    getInbox: async (p) => wholeInbox(await call("GET", `/api/v1/projects/${id(p)}/inbox`)),
    listSkills: (p) => call("GET", p ? `/api/v1/skills?project=${id(p)}` : "/api/v1/skills"),
    installSkill: (req) => call("POST", "/api/v1/skills:install", req),
    getDiagram: async (p) => {
      try {
        return await call<Diagram>("GET", `/api/v1/projects/${id(p)}/diagram`);
      } catch (e) {
        // A project nobody drew yet is an answer, not a failure.
        if (e instanceof ApiError && e.code === "not_found") {
          return null;
        }
        throw e;
      }
    },
    subscribe: events.subscribe,
  };
}

// whole fills in what the runtime may leave out of a report: a field that is
// not set yet, or an empty list sent as null. Screens then read every field
// without asking whether it is there.
function whole(r: Report): Report {
  const facts = r.facts ?? ({} as Report["facts"]);
  return {
    ...r,
    summary: r.summary ?? null,
    submittedAt: r.submittedAt ?? null,
    updatedAt: r.updatedAt ?? null,
    changeRequests: r.changeRequests ?? [],
    delivery: wholeDelivery(r.delivery),
    facts: {
      ...facts,
      commits: facts.commits ?? [],
      files: facts.files ?? { changed: 0, insertions: 0, deletions: 0 },
      verdict: facts.verdict ?? null,
      runId: facts.runId ?? null,
      newFailures: facts.newFailures ?? [],
      conflicts: facts.conflicts ?? [],
    },
  };
}

// wholeInbox fills in the lists and counts the runtime may leave out, and
// each row's delivery as a work board item's.
function wholeInbox(i: Partial<Inbox>): Inbox {
  const counts = { needs_you: 0, blocked: 0, in_progress: 0, unsubmitted: 0, idle: 0, done: 0, ...i.counts };
  const rows = (i.rows ?? []).map((r) => ({
    ...r,
    reasons: r.reasons ?? [],
    run: r.run ?? null,
    files: r.files ?? [],
    delivery: wholeDelivery(r.delivery),
    landed: r.landed ?? false,
  }));
  return { projectId: i.projectId ?? "", counts, rows, warnings: i.warnings ?? [] };
}

// noDelivery is the delivery of a checkout nothing was asked for.
export function noDelivery(): Delivery {
  return {
    state: "none",
    how: "",
    into: "",
    head: "",
    commit: "",
    runId: "",
    reason: "",
    detail: "",
    conflicts: [],
    agentId: "",
    url: "",
    at: "",
  };
}

// wholeDelivery fills in what the runtime may leave out of a delivery: empty
// fields it omits, and an empty list sent as null.
export function wholeDelivery(d: Partial<Delivery> | null | undefined): Delivery {
  const empty = noDelivery();
  if (!d) {
    return empty;
  }
  return {
    state: d.state ?? empty.state,
    how: d.how ?? empty.how,
    into: d.into ?? empty.into,
    head: d.head ?? empty.head,
    commit: d.commit ?? empty.commit,
    runId: d.runId ?? empty.runId,
    reason: d.reason ?? empty.reason,
    detail: d.detail ?? empty.detail,
    conflicts: d.conflicts ?? empty.conflicts,
    agentId: d.agentId ?? empty.agentId,
    url: d.url ?? empty.url,
    at: d.at ?? empty.at,
  };
}

// sharedEvents keeps one /api/v1/events stream for every subscriber. A browser
// opens at most six HTTP/1.1 connections to the runtime, and a stream holds
// one for as long as it is open, so a stream per subscriber would starve the
// API calls. The stream opens with the first subscriber and closes with the
// last.
function sharedEvents(url: string) {
  const listeners = new Set<(e: RuntimeEvent) => void>();
  let source: EventSource | null = null;

  const deliver = (m: MessageEvent<string>) => {
    const e = JSON.parse(m.data) as RuntimeEvent;
    // A copy, so a listener that unsubscribes does not skip the next one.
    for (const listener of Array.from(listeners)) {
      try {
        listener(e);
      } catch (err) {
        // One screen's mistake must not stop the others from updating.
        console.error(err);
      }
    }
  };

  return {
    subscribe(onEvent: (e: RuntimeEvent) => void): () => void {
      // Wrap so the same function can subscribe twice and leave once each.
      const listener = (e: RuntimeEvent) => onEvent(e);
      listeners.add(listener);
      if (!source) {
        source = new EventSource(url);
        source.addEventListener("message", deliver);
      }
      return () => {
        if (!listeners.delete(listener) || listeners.size > 0 || !source) {
          return;
        }
        source.close();
        source = null;
      };
    },
  };
}
