// The runtime API's types under the names the web uses. The types come from
// the Go structs the runtime encodes: tygo generates ./generated/ from them
// (see tygo.yaml at the repository root), and those files are never edited by
// hand. This file only renames them, and states the few shapes no Go type
// does: Run and TestRun as Test's MarshalJSON writes them, SetupCheck, and
// RuntimeEvent.

import type * as api from "./generated/api";
import type * as evidence from "./generated/evidence";

export type {
  CheckoutView as Checkout,
  DeliveryOptions,
  DiagramView as Diagram,
  Health,
  LimitsView as AgentLimits,
  SkillInstall,
  SkillInstallRequest,
  SkillsOverview,
} from "./generated/api";
export type {
  Check as AgentSignInCheck,
  Limits as RoleLimits,
  LoginFlow as AgentLogin,
  LoginStatus as AgentLoginStatus,
  State as AgentSignIn,
} from "./generated/agent";
export type {
  AgentState,
  Board as WorkBoard,
  Group as InboxGroup,
  Inbox,
  Instance as StackInstance,
  InstanceState,
  Item as WorkItem,
  Kind as InboxReasonKind,
  Project,
  ProjectRepo,
  Reason as InboxReason,
  Repo,
  Row as InboxRow,
  RunProgress as InboxRun,
  Stack,
  StackService,
} from "./generated/checkout";
export type {
  AppListed as AppSettings,
  DeliveryListed as DeliverySettings,
  Listing as RepoTests,
  MachineListing as MachineSettings,
  ReportListed as ReportSettings,
  Scope as RunScope,
  ServiceKind,
  State as ServiceState,
  TestListed as DeclaredTest,
  WorkspaceListed as WorkspaceSettings,
} from "./generated/config";
export type {
  AgentItem,
  AgentRecord,
  AgentState as AgentRunState,
  Case as TestCase,
  Delivery,
  DeliveryReason,
  DeliveryState,
  Exploration,
  Reason as VerdictReason,
  ReportRef,
  ReportState,
  Role as AgentRole,
  SignIn as SignInWay,
  SourceState,
  State as VerdictState,
  Status as RunStatus,
  TestState,
  Verdict,
} from "./generated/evidence";
export type {
  Branch as GraphBranch,
  Commit as GraphCommit,
  FileChange,
  FileStat as ChangedFile,
  Graph as RepoGraph,
} from "./generated/git";
export type { ChangeRequest, Commit, Facts as ReportFacts, VersionView as ReportVersion, View as Report } from "./generated/report";
export type {
  Check as EnvironmentCheck,
  ConnectorState as SkillState,
  Environment,
  Group as SkillAgent,
  Place as SkillPlace,
  Scope as SkillScope,
  Target as SkillTarget,
  View as UpdateView,
} from "./generated/setup";

// A test as evidence.Test's MarshalJSON writes it: the counts of failed cases
// the base branch passes or lacks (newFailures) and fails too
// (baseFailures), present only when the cases were compared. The Go fields
// are `json:"-"` and added by that method, so tygo cannot see them.
export interface TestRun extends evidence.Test {
  newFailures?: number;
  baseFailures?: number;
}

// A run the runtime recorded. evidence.Info leaves the ID, checkout and
// start out of a run that `redpact test` ran without a runtime; the runtime
// always sets them.
export interface Run extends Omit<evidence.Run, "id" | "checkoutId" | "startedAt" | "tests"> {
  id: string;
  checkoutId: string;
  startedAt: string;
  tests: TestRun[];
}

// The answer to a settings check. api.SetupOutput also answers scans and
// writes, so its fields are optional; a check always sets these.
export type SetupCheck = api.SetupOutput & Required<Pick<api.SetupOutput, "state" | "tests" | "warnings">>;

// The runtime sends every event as one flat evidence.Event whose fields
// apply by type; the code that publishes an event decides which, and no Go
// type says so. This union restates it so screens can narrow on `type`.
type EventOf<T extends string, K extends keyof evidence.Event> = { type: T; at: string } & Required<Pick<evidence.Event, K>>;

export type RuntimeEvent =
  | EventOf<"run.queued" | "run.started", "runId" | "checkoutId">
  | EventOf<"test.started", "runId" | "checkoutId" | "test" | "command">
  // One or more whole lines of a test's output.
  | EventOf<"test.log", "runId" | "checkoutId" | "test" | "text">
  | EventOf<"test.finished", "runId" | "checkoutId" | "test" | "result">
  | EventOf<"run.finished", "runId" | "checkoutId" | "result" | "verdict">
  // A summary or a change request.
  | EventOf<"report.updated", "reportId" | "checkoutId">
  // An agent handed in a project's architecture diagram.
  | EventOf<"diagram.updated", "projectId">
  // Git state moved outside a run: a commit, a branch switch or staged
  // files in checkoutId's worktree, or, without it, a branch or the list of
  // worktrees every checkout of a repository shares.
  | (EventOf<"checkout.changed", never> & Pick<evidence.Event, "checkoutId">)
  // Every change of a delivery; `state` is the report's.
  | EventOf<"merge.state", "checkoutId" | "state" | "delivery">
  // An agent Redpact started began or ended.
  | EventOf<"agent.started" | "agent.finished", "agentId" | "checkoutId" | "agent">
  // What it said or did since the last one.
  | EventOf<"agent.output", "agentId" | "checkoutId" | "items">;
