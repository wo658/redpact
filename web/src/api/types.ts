// Draft API types for the runtime HTTP API.
// Hand-written until the JSON Schema in /schema exists; then they are replaced
// by generated types and these names should keep matching.

export type VerdictState = "ready" | "blocked" | "stale" | "unverified";

export type VerdictReason =
  | "new_failures"
  | "conflict"
  | "schema_conflict"
  | "perf_regression"
  | "base_moved"
  | "source_changed"
  | "not_run"
  | "not_compared"
  | "flaky"
  | "partial";

export interface Verdict {
  state: VerdictState;
  reasons: VerdictReason[];
}

export type ReportState = "draft" | "review" | "merging" | "merged" | "merge_failed" | "pr_open";

// ReportRef is a checkout's and a work item's `report` once a summary was
// submitted; null before. Its id is the checkout's id.
export interface ReportRef {
  id: string;
  state: ReportState;
  submittedAt: string;
}

export interface ChangeRequest {
  // Numbered from 1 within the report.
  id: number;
  body: string;
  at: string;
  // Closed by the next summary the agent submits.
  open: boolean;
  // "redpact" for the request the merge manager adds after a conflict;
  // absent for a person's.
  by?: "redpact";
}

// What Redpact knows about the work, worked out each time the report is read.
export interface ReportFacts {
  branch: string;
  base: string;
  head: string;
  ahead: number;
  behind: number;
  // base..HEAD, newest first, at most 50.
  commits: Commit[];
  // Files that differ between the merge base and the worktree, uncommitted
  // changes included.
  files: { changed: number; insertions: number; deletions: number };
  uncommitted: boolean;
  // The checkout's current verdict and its last finished run; null before
  // the first run.
  verdict: Verdict | null;
  runId: string | null;
  // That run's new_failure tests, by name, and its conflicted paths.
  newFailures: string[];
  conflicts: string[];
}

// Report is a checkout's work report: what the agent says
// about its work, next to what Redpact knows. A checkout without a summary
// answers a draft at version 0.
export interface Report {
  id: string;
  checkoutId: string;
  // Goes up by one with each submitted summary; a merge request names it.
  version: number;
  state: ReportState;
  // stale: the worktree's code is no longer the code the summary was written on.
  // format: how text is shown; text for summaries stored before formats were kept.
  summary: { text: string; format: "html" | "markdown" | "text"; at: string; stale: boolean } | null;
  facts: ReportFacts;
  changeRequests: ChangeRequest[];
  // The versions on record, oldest first, each with the text submitted with it.
  versions: ReportVersion[];
  // Where the merge manager stands with landing the work;
  // state "none" unless a delivery stands for this version and code.
  delivery: Delivery;
  submittedAt: string | null;
  updatedAt: string | null;
}

// One version of a work report. summary is "" when its text was not kept:
// earlier versions of reports stored before the texts were.
export interface ReportVersion {
  version: number;
  head: string;
  submittedAt: string;
  summary: string;
}

// What changed from version n-1 to n of a work report, for a person who reads
// a newer version (schema/version-diff-output.schema.json).
export interface VersionPoint {
  version: number;
  head: string;
  // The base branch's commit then; empty when not known.
  base: string;
  submittedAt: string;
}

export interface VersionDiff {
  reportId: string;
  version: number;
  from: VersionPoint;
  to: VersionPoint;
  // The earlier head is no ancestor of the later one: a rebase or reset.
  rewritten: boolean;
  commits: Commit[];
  commitsTruncated: boolean;
  files: { path: string; insertions: number; deletions: number; binary: boolean }[];
  filesTruncated: boolean;
  totals: { changed: number; insertions: number; deletions: number };
  // How far the base branch moved since version n came in; null when not known.
  base: { name: string; from: string; to: string; commits: number } | null;
  changeRequests: ChangeRequest[];
}

export type TestStatus = "healthy" | "new_failure" | "broken_on_base" | "flaky" | "not_compared";

export interface Exploration {
  title: string;
  commit: string;
  started: string;
  result: string;
  note: string;
  requests: { method: string; path: string; status: string; durationMs: number; request: string; response: string; error?: string }[];
}

export interface Checkout {
  explorations?: Exploration[];
  id: string;
  // The project whose service list names the repository, or the
  // repository's own id.
  projectId: string;
  repoId: string;
  repo: string;
  branch: string;
  base: string;
  path: string;
  ahead: number;
  behind: number;
  verdict: Verdict | null;
  report: ReportRef | null;
  // The delivery that still stands, with its place in the merge queue
  // while it waits; absent when nothing was asked.
  delivery?: Delivery;
  queuePosition: number | null;
  lastRunId: string | null;
  // The latest finished full run, which verdict comes from.
  lastFullRunId: string | null;
  updatedAt: string;
}

export interface Commit {
  sha: string;
  message: string;
  author: string;
  at: string;
  verdict: VerdictState | null;
}

// Repository-wide commit DAG for the main Git graph screen.
// A commit has the subject line only; the API carries no email or body.
export interface GraphCommit extends Commit {
  parents: string[];
}

export interface GraphBranch {
  name: string;
  sha: string;
  // Set for branches Redpact tracks as a checkout; the base branch has none.
  checkoutId: string | null;
  // Remote-tracking ref such as "origin/main", as of the last fetch.
  remote?: boolean;
}

export interface RepoGraph {
  repo: string;
  base: string;
  // When remote-tracking refs were last fetched.
  fetchedAt?: string;
  commits: GraphCommit[];
  branches: GraphBranch[];
}

// WorkItem is one agent task seen against the base branch: what it is for,
// what the agent did, and what is not merged yet. It backs the home screen.
// working: an agent Redpact started runs in the checkout; editing: its files
// changed in the last two minutes.
export type AgentState = "working" | "editing" | "idle";

export type WorkEventKind = "started" | "commit" | "test" | "report" | "change_request" | "merge_failed" | "base_moved";

export interface WorkEvent {
  at: string;
  kind: WorkEventKind;
  label: string;
  outcome?: "passed" | "failed";
}

export interface ChangedFile {
  path: string;
  insertions: number;
  deletions: number;
}

// Where a worktree's branch was sent: merged into the local branch `into`,
// or pushed with a pull request on origin's.
export type DeliveryState = "none" | "queued" | "merging" | "resolving" | "pushing" | "merged" | "pr_open" | "conflict" | "failed";

// Why nothing was landed; empty unless the state is conflict or failed.
export type DeliveryReason =
  | ""
  | "stale"
  | "uncommitted"
  | "conflict"
  | "tests_failed"
  | "target_moved"
  | "target_dirty"
  | "agent_failed"
  | "agent_overreach"
  | "remote_diverged"
  | "base_not_merged"
  | "push_failed"
  | "gh_failed"
  | "pr_closed"
  | "canceled";

// A field that does not apply holds its empty value, as the runtime sends it.
export interface Delivery {
  state: DeliveryState;
  how: "merge" | "pr" | "";
  into: string;
  // The branch head that was delivered, and the merge commit; `commit` stays
  // empty when `into` already had the work.
  head: string;
  commit: string;
  // The run that tested the merged code; its log is the evidence.
  runId: string;
  reason: DeliveryReason;
  detail: string;
  // The paths that conflicted; after a merge agent, the paths it resolved.
  conflicts: string[];
  // The merge agent that worked on the conflict, when one did.
  agentId: string;
  // The pull request's address once it is open; empty otherwise.
  url: string;
  at: string;
  // While queued, its place in the repository's merge queue (1 is next).
  position?: number;
}

// Which ways of delivering a worktree's work the runtime can offer:
// `how` is the one its settings pick first.
export interface DeliveryOptions {
  how: "merge" | "pr";
  pr: {
    available: boolean;
    // Why not, when it is not available.
    reason: string;
    // origin's URL, shown before the first push.
    remote: string;
  };
}

// The agent CLI session running in a worktree, as reported by the agent's
// hooks. States follow what Git clients with agent support show.
export type SessionState = "error" | "awaiting_approval" | "needs_response" | "using_tool" | "thinking" | "running" | "waiting_for_input";

export interface AgentSession {
  state: SessionState;
  // What the agent is doing or asking, e.g. "Edit src/search/Ranking.kt".
  detail: string;
  since: string;
}

export interface WorkItem {
  checkoutId: string;
  // The worktree's folder.
  path: string;
  branch: string;
  base: string;
  // Always the branch name; work is named by its branch.
  title: string;
  agent: string;
  agentState: AgentState;
  session: AgentSession | null;
  delivery: Delivery;
  // The base commit the worktree started from.
  forkedFrom: string;
  forkedAt: string;
  ahead: number;
  behind: number;
  // The branch's own commits are on its base: merged, through Redpact or not.
  landed: boolean;
  verdict: Verdict | null;
  report: ReportRef | null;
  queuePosition: number | null;
  files: ChangedFile[];
  // Changes in the worktree that are not committed yet, like a Git client's
  // "working changes" row. Null when the worktree is clean.
  uncommitted: { files: number; insertions: number; deletions: number; at: string } | null;
  activity: WorkEvent[];
  updatedAt: string;
}

// The review inbox (GET /api/projects/{project}/inbox): a project's work,
// grouped by what it needs from a person, the groups in this order.
export type InboxGroup = "needs_you" | "blocked" | "in_progress" | "unsubmitted" | "idle" | "done";

export type InboxReasonKind =
  | VerdictReason
  | "base_failures"
  | "uncommitted"
  | "running"
  | "queued"
  | "delivering"
  | "delivery_failed"
  | "merged"
  // Redpact opened a pull request; detail is its URL.
  | "pr_open"
  | "review"
  | "changes_requested"
  | "no_report"
  | "not_tested"
  | "agent_active"
  // Commits or changes of the branch's own that no run tested and no
  // report covers; count is the commits ahead.
  | "unsubmitted";

// Why a row is in its group. count counts tests (or paths, files, commits,
// requests); cases the failed test cases behind new_failures and
// base_failures when results were read.
export interface InboxReason {
  kind: InboxReasonKind;
  count?: number;
  cases?: number;
  tests?: string[];
  paths?: string[];
  detail?: string;
}

export interface InboxRun {
  id: string;
  status: string;
  tests: { test: string; status: string; result?: string }[];
}

export interface InboxRow extends WorkItem {
  repoId: string;
  repo: string;
  group: InboxGroup;
  reasons: InboxReason[];
  // The run under way, or null.
  run: InboxRun | null;
}

export interface Inbox {
  projectId: string;
  counts: Record<InboxGroup, number>;
  rows: InboxRow[];
  // Repositories whose work could not be read.
  warnings: string[];
}

export interface WorkBoard {
  repo: string;
  base: string;
  // Base commits from the oldest fork point to the head, newest first.
  baseCommits: { sha: string; message: string; at: string }[];
  items: WorkItem[];
  // Checkouts left off because git could not read them, such as one whose
  // folder was deleted. Runtimes before this field send none.
  warnings?: string[];
}

// A file the merge would change: its content at the merge base and at the
// branch head. Null means the file does not exist on that side.
export interface FileChange {
  path: string;
  status: "added" | "modified" | "deleted";
  old: string[] | null;
  new: string[] | null;
}

// The run model (schema/run.schema.json): a run is one
// `redpact test` request in one checkout; each test is one command judged
// by its exit code.
export type RunStatus = "queued" | "running" | "finished" | "canceled";

export interface TestRun {
  name: string;
  mode: "in-process" | "out-of-process";
  // The command that ran: the change command when narrowed.
  command: string;
  // True when command is the test's change command.
  narrowed?: boolean;
  status: RunStatus;
  // passed: exit code 0; failed: any other; runner_failed: did not run to
  // its end. The log says why a test failed.
  result?: "passed" | "failed" | "runner_failed";
  exitCode?: number;
  // Why the result is runner_failed.
  detail?: string;
  durationMs?: number;
  // What the result means next to the base branch; set
  // when the command ran to its end.
  state?: TestState;
  // How many times the command ran to its end on this same code.
  runs?: number;
  // The same command's result on the base branch; its log is the test
  // named `${name}@base`.
  base?: {
    result: "passed" | "failed" | "runner_failed";
    exitCode?: number;
    detail?: string;
    durationMs?: number;
  };
  // Cases the test's results name, by status; absent
  // without a results setting or when they could not be read.
  caseCounts?: { passed: number; failed: number; skipped: number };
  // The failed cases, at most 100; a client names one by its index.
  cases?: TestCase[];
  // Failed cases the base branch passes or lacks, and those it fails too;
  // absent when the cases were not compared.
  newFailures?: number;
  baseFailures?: number;
}

export interface TestCase {
  suite?: string;
  name: string;
  status: "passed" | "failed" | "skipped";
  durationMs?: number;
  message?: string;
  // 1-based, inclusive lines of the test's log that hold the case's output.
  log?: { from: number; to: number };
  state?: "new_failure" | "broken_on_base";
}

export type TestState = "healthy" | "new_failure" | "broken_on_base" | "flaky" | "not_compared";

export interface SourceState {
  commit: string;
  // Hash of uncommitted changes; empty when clean.
  changes: string;
  // Git tree of the worktree's content; the same before and after
  // committing it as it is.
  tree?: string;
}

export interface Run {
  id: string;
  checkoutId: string;
  worktree: string;
  status: RunStatus;
  // "merge": the merge manager's run on the merged code.
  purpose?: string;
  result?: "passed" | "failed";
  verdict: Verdict;
  startedAt: string;
  finishedAt?: string;
  source?: { start?: SourceState; end?: SourceState };
  // What the run covered; absent before scopes. Only a full
  // run may be ready.
  scope?: RunScope;
  // Why a change run became a full run.
  escalated?: "settings_changed" | "unmatched_change" | "no_base";
  // The commit the changes were counted from.
  mergeBase?: string;
  // Default tests a change run left out.
  skipped?: { name: string; reason: "unaffected" }[];
  // The base branch as it was when the run started.
  base?: { branch: string; commit: string };
  warnings?: string[];
  // Paths that conflict when the worktree's HEAD is merged into the base
  // commit the run started with.
  conflicts?: string[];
  tests: TestRun[];
}

export type RunScope = "change" | "full" | "named";

// Runtime events; every event has `at`.
export type RuntimeEvent =
  | { type: "run.queued" | "run.started"; at: string; runId: string; checkoutId: string }
  | { type: "test.started"; at: string; runId: string; checkoutId: string; test: string; command: string }
  // One or more whole lines of a test's output.
  | { type: "test.log"; at: string; runId: string; checkoutId: string; test: string; text: string }
  | {
      type: "test.finished";
      at: string;
      runId: string;
      checkoutId: string;
      test: string;
      result: string;
    }
  | { type: "run.finished"; at: string; runId: string; checkoutId: string; result: string; verdict: Verdict }
  // A summary or a change request.
  | { type: "report.updated"; at: string; reportId: string; checkoutId: string }
  // An agent handed in a project's architecture diagram.
  | { type: "diagram.updated"; at: string; projectId: string }
  // Git state moved outside a run: a commit, a branch switch or staged
  // files in checkoutId's worktree, or, without it, a branch or the list of
  // worktrees every checkout of a repository shares.
  | { type: "checkout.changed"; at: string; checkoutId?: string }
  // Every change of a delivery; `state` is the report's.
  | { type: "merge.state"; at: string; checkoutId: string; state: ReportState; delivery: Delivery }
  // An agent Redpact started began or ended.
  | { type: "agent.started" | "agent.finished"; at: string; agentId: string; checkoutId: string; agent: AgentRecord }
  // What it said or did since the last one.
  | { type: "agent.output"; at: string; agentId: string; checkoutId: string; items: AgentItem[] };

// An agent Redpact started itself: a merge
// agent, an ask agent answering a person's question about a report, or a
// setup agent helping them set a worktree up. Its record never holds a
// token.
export type AgentRole = "merge" | "infra" | "ask" | "setup";
export type AgentRunState = "running" | "exited" | "failed" | "cli_missing" | "not_signed_in";

export interface AgentRecord {
  id: string;
  checkoutId: string;
  role: AgentRole;
  cli: string;
  signIn: string;
  state: AgentRunState;
  startedAt: string;
  endedAt: string | null;
  exitCode: number | null;
  // An ask agent's conversation, the person's question and the report
  // version it reviews; absent for other roles.
  session?: string;
  message?: string;
  reportVersion?: number;
}

// How the agents Redpact starts sign in to Claude: the
// user's own `claude` login, or a setup token stored in config.json. The
// runtime never answers the token itself.
export type SignInWay = "login" | "token";

export interface AgentSignIn {
  way: SignInWay;
  tokenStored: boolean;
}

// Whether the agents Redpact starts can sign in: the CLI is installed and
// either a token is stored or the CLI is logged in itself. Asking the CLI
// takes a few seconds; error says why it could not be asked.
export interface AgentSignInCheck extends AgentSignIn {
  cli: { installed: boolean; loggedIn: boolean; method?: string };
  ready: boolean;
  error?: string;
}

// The machine's state (GET /api/environment): the tools Redpact needs and
// the Docker engine.
export interface EnvironmentCheck {
  name: string;
  kind: "git" | "tool" | "docker" | "agent";
  level: "ok" | "error" | "warning";
  version?: string;
  path?: string;
  detail?: string;
  install?: string;
}

export interface Environment {
  ok: boolean;
  checkedAt: string;
  docker: { reachable: boolean; addr: string; reason: string; fix: string };
  checks: EnvironmentCheck[];
  next: string;
}

// A sign-in from the browser: the runtime runs `claude setup-token`, shows
// its Claude sign-in page and types in the code the page gives. It
// never answers the token.
export type AgentLoginStatus = "none" | "starting" | "open" | "finishing" | "done" | "failed" | "canceled";

export interface AgentLogin {
  status: AgentLoginStatus;
  // The Claude sign-in page while status is "open".
  url?: string;
  wantsCode: boolean;
  error?: string;
}

// The fixed limits of the agents Redpact starts, read from
// the command line the runtime builds. No setting widens them.
export interface RoleLimits {
  role: AgentRole;
  // "worktree": its own worktree, and Redpact does every Git write.
  writes: "worktree" | "nothing";
  // Claude tools allowed; every other tool is refused.
  tools: string[];
  // Tools refused by name as well.
  denied: string[];
  // "socket": the Redpact daemon's socket only.
  network: "none" | "socket";
}

export interface AgentLimits {
  harness: "claude";
  timeoutMinutes: number;
  // Home folders no agent may read, as ~/ paths.
  unreadable: string[];
  dataFolderUnreadable: boolean;
  roles: RoleLimits[];
}

// A check of proposed settings: every test ran once.
export interface SetupCheck {
  state: "passed" | "failing" | "broken";
  tests: { name: string; dir?: string; command: string; result: string; exitCode: number; detail?: string; logTail: string }[];
  warnings: string[];
}

// One thing an agent said or did, read from its output.
export interface AgentItem {
  kind: "text" | "tool" | "error" | "note";
  tool?: string;
  text?: string;
}

// Projects, repositories and the dependency stack: a project
// is the repositories that share one stack, defined in the repository that
// owns it. A repository that names no project is its own project.
export interface Project {
  id: string;
  name: string;
  // True for a project kept in a service list.
  listed?: boolean;
  stackRepoId: string;
  repoIds: string[];
  repos?: ProjectRepo[];
}

export interface ProjectRepo {
  id: string;
  name: string;
  path: string;
  // Redpact has seen a checkout of it, so the repository API can read it.
  known: boolean;
}

export interface Repo {
  id: string;
  projectId: string;
  name: string;
  path: string;
  base: string;
}

// Whether runs can use the service now: down when it runs in a container
// and Docker does not answer, starting while an instance of it starts.
export type ServiceState = "ready" | "starting" | "down";

// Where a service's definition comes from.
export type ServiceKind = "inline" | "compose" | "external" | "app";

export type InstanceState = "starting" | "running" | "failed";

// One running copy of a service, started for a test run.
export interface StackInstance {
  service: string;
  // The checkout whose run started it.
  checkoutId: string;
  worktree: string;
  // The base branch's worktree Redpact keeps to compare failures;
  // checkoutId then names no known checkout.
  base?: boolean;
  state: InstanceState;
  host?: string;
  // A container port, or "0" for an app, to its host port.
  ports?: Record<string, number>;
  // The code an app runs, for another repository's app.
  commit?: string;
  detail?: string;
  startedAt: string;
}

// One service of a project's list, as GET /api/projects/<project>/stack
// answers it (internal/domain/history.StackService).
export interface StackService {
  name: string;
  kind: ServiceKind;
  // inline: container or process; external: external.
  provider?: string;
  // The repository a Compose file or an app belongs to.
  repo?: string;
  image?: string;
  // A Compose service's file and its name there.
  path?: string;
  composeService?: string;
  // Which code an app runs for other repositories' tests: base or pin:<rev>.
  source?: string;
  state: ServiceState;
  // Why, when it is not ready.
  detail: string;
  // An external service's variants; the first is the default.
  variants: string[];
  uses: string[];
  instances: StackInstance[];
}

export interface Stack {
  projectId: string;
  services: StackService[];
}

// GET /api/projects/<project>/diagram: the architecture page
// an agent drew for a project. Redpact keeps it as it came and never reads
// it; show it at `url` in an <iframe sandbox="">, where it runs no script.
export interface Diagram {
  projectId: string;
  // When the agent handed it in.
  updatedAt: string;
  // The page's size.
  bytes: number;
  // Where the page is served; it changes with every new page.
  url: string;
}

// GET /api/repos/<repo>/tests: the tests the repository's settings declare.
export interface DeclaredTest {
  name: string;
  mode: "in-process" | "out-of-process";
  dir?: string;
  command: string;
  // A duration such as "30m0s".
  timeout: string;
  // Whether `redpact test` runs it without names.
  default: boolean;
  // Left out when the settings do not set them.
  changeCommand?: string;
  paths?: string[];
  uses?: string[];
  results?: { format: string; path?: string };
  // set values come from the committed settings file.
  env?: { passthrough?: string[]; set?: Record<string, string> };
}

// How work reports are written; a field left out is not set.
export interface ReportSettings {
  language?: string;
  format?: string;
  style?: string;
}

// The way of delivering the web UI offers first.
export interface DeliverySettings {
  how: "merge" | "pr";
}

// How Redpact builds and starts a repository's app.
export interface AppSettings {
  build?: string;
  command: string;
  dir?: string;
  env?: Record<string, string>;
  readyPath?: string;
  readyTimeout: string;
}

// The container a repository's tests run in.
export interface WorkspaceSettings {
  image: string;
  cache?: string[];
  include?: string[];
  docker: boolean;
}

// GET /api/machine: the machine's config.json. Secrets are named only.
export interface MachineSettings {
  port: number;
  // False when port is the default, which gives way to a free port.
  portFixed: boolean;
  dockerHost?: string;
  secrets: string[];
  report?: ReportSettings;
  delivery?: DeliverySettings;
}

export interface RepoTests {
  // False when .redpact/settings.json is missing.
  found: boolean;
  // False when the settings cannot be used; `error` says why.
  valid: boolean;
  error?: string;
  tests: DeclaredTest[];
  warnings: string[];
  app?: AppSettings;
  workspace?: WorkspaceSettings;
  report?: ReportSettings;
  delivery?: DeliverySettings;
}

// The connector skill: the short skill that
// points a coding agent at `redpact guide`.
export type SkillTarget = "claude" | "codex";
// user: every project of the person; repo: one repository, committed with it.
export type SkillScope = "user" | "repo";
// installed: the file matches the embedded skill. update_available: Redpact
// wrote it, but it differs. conflict: a file Redpact did not write is in the
// way; an install never overwrites it. not_supported: Redpact cannot install
// for this agent yet. no_worktree: the repository's folder is gone.
export type SkillState = "installed" | "update_available" | "not_installed" | "conflict" | "not_supported" | "no_worktree";

// One install target and what it holds.
export interface SkillPlace {
  scope: SkillScope;
  // Repo scope only.
  repoId?: string;
  repoName?: string;
  // Absent where Redpact cannot install.
  path?: string;
  state: SkillState;
}

// One coding agent's targets.
export interface SkillAgent {
  target: SkillTarget;
  places: SkillPlace[];
}

// GET /api/skills?project=<id>: Claude in user scope and in each repository
// of the project, then Codex.
export interface SkillsOverview {
  agents: SkillAgent[];
}

// POST /api/skills/install. repo is a repository id, required in repo scope.
export interface SkillInstallRequest {
  target: SkillTarget;
  scope: SkillScope;
  repo?: string;
}

export interface SkillInstall {
  target: SkillTarget;
  scope: SkillScope;
  repo?: string;
  path: string;
  action: "created" | "updated" | "unchanged";
}

// GET /api/health.
export interface Health {
  version: string;
}

// GET and POST /api/update: the running build and the newest published
// one, looked up once a day.
export interface UpdateView {
  current: string;
  latest?: string;
  available: boolean;
  checkedAt?: string;
  // A build from a checkout is never updated by Redpact.
  fromSource: boolean;
  // The new binary is in place; the runtime restarts once its runs end.
  updating: boolean;
}
