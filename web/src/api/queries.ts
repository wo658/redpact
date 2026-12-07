import useSWR, { type SWRConfiguration, type SWRResponse } from "swr";
import { useClient } from "./context";
import type {
  AgentItem,
  AgentLimits,
  AgentRecord,
  AgentSignIn,
  AgentSignInCheck,
  Environment,
  Checkout,
  DeliveryOptions,
  Diagram,
  FileChange,
  Health,
  MachineSettings,
  Inbox,
  Project,
  Repo,
  RepoGraph,
  RepoTests,
  Report,
  Run,
  SkillsOverview,
  Stack,
  UpdateView,
  VersionDiff,
  WorkBoard,
} from "./types";

// Each screen asks for data through a hook here, so the cache keys and how
// fresh each kind of data must be live in one file. api/live.ts refreshes
// these keys from runtime events. Every hook returns { data, error, loading }.

export type Loaded<T> = { data?: T; error?: string; loading: boolean };

function loaded<T>(r: SWRResponse<T, Error>): Loaded<T> {
  return { data: r.data, error: r.error?.message, loading: r.isLoading };
}

// How often a worktree's uncommitted changes are asked for again. No event
// says they changed, since an agent edits files without telling the runtime.
const wipRefresh = 5000;

// liveOptions: a commit never changes, so its data is fetched once. "wip:"
// stands for a worktree's uncommitted changes, which do.
export function liveOptions(sha: string) {
  const wip = sha.startsWith("wip:");
  return {
    revalidateIfStale: wip,
    revalidateOnFocus: wip,
    revalidateOnReconnect: wip,
    refreshInterval: wip ? wipRefresh : 0,
  } satisfies SWRConfiguration;
}

// How often git-backed views are asked for again. The runtime watches git
// and sends checkout.changed for commits, branch switches and worktrees, so
// this only catches what its watch missed.
const gitRefresh = 30_000;

// How often a worktree's uncommitted files are asked for again. Saving a
// file changes nothing git keeps, so no event covers it.
const editRefresh = 10_000;

// Runtime and project facts: fetched once, again when the window regains
// focus or the network returns (SWR's defaults).
export function useProjects(): Loaded<{ projects: Project[]; repos: Repo[] }> {
  const client = useClient();
  return loaded(useSWR(["projects"], () => client.listProjects()));
}

// The runtime's health; `refresh` asks again at once, for a Try again button.
// pollMs asks again on its own, while the runtime restarts.
export function useHealth(pollMs = 0): Loaded<Health> & { refresh: () => void } {
  const client = useClient();
  const r = useSWR(["health"], () => client.getHealth(), { refreshInterval: pollMs });
  return { ...loaded(r), refresh: () => void r.mutate() };
}

// The running build and the newest published one, which the runtime looks
// up once a day.
export function useUpdate(): Loaded<UpdateView> & { refresh: () => Promise<unknown> } {
  const client = useClient();
  const r = useSWR(["update"], () => client.getUpdate());
  return { ...loaded(r), refresh: () => r.mutate() };
}

// A project's services; `refresh` asks again at once, for Check again.
export function useStack(projectId: string | undefined): Loaded<Stack> & { refresh: () => void } {
  const client = useClient();
  const r = useSWR(projectId ? ["stack", projectId] : null, () => client.getStack(projectId!));
  return { ...loaded(r), refresh: () => void r.mutate() };
}

// Where the connector skill is installed; `refresh` after an install.
export function useSkills(projectId: string | undefined): Loaded<SkillsOverview> & { refresh: () => Promise<unknown> } {
  const client = useClient();
  const r = useSWR(projectId ? ["skills", projectId] : null, () => client.listSkills(projectId));
  return { ...loaded(r), refresh: () => r.mutate() };
}

// How agents sign in; `set` keeps the state a store or remove answered.
// The answer never holds the token.
export function useAgentSignIn(): Loaded<AgentSignIn> & { set: (s: AgentSignIn) => void } {
  const client = useClient();
  const r = useSWR(["agent-sign-in"], () => client.getAgentSignIn());
  return { ...loaded(r), set: (s) => void r.mutate(s, { revalidate: false }) };
}

// Whether agents can sign in, asking the CLI too (a few seconds);
// `refresh` asks again.
export function useAgentSignInCheck(): Loaded<AgentSignInCheck> & { refresh: () => void } {
  const client = useClient();
  const r = useSWR(["agent-sign-in-check"], () => client.checkAgentSignIn(), { revalidateOnFocus: false });
  return { ...loaded(r), refresh: () => void r.mutate() };
}

// The machine's tools and Docker engine; `refresh` checks them afresh.
export function useEnvironment(): Loaded<Environment> & { refresh: () => void } {
  const client = useClient();
  const r = useSWR(["environment"], () => client.getEnvironment(false));
  return { ...loaded(r), refresh: () => void r.mutate(client.getEnvironment(true)) };
}

// The agents' limits are fixed by the runtime's build.
export function useAgentLimits(): Loaded<AgentLimits> {
  const client = useClient();
  return loaded(useSWR(["agent-limits"], () => client.getAgentLimits()));
}

// Every checkout the runtime knows.
export function useCheckouts(): Loaded<Checkout[]> {
  const client = useClient();
  return loaded(useSWR(["checkouts"], () => client.listCheckouts()));
}

// The agents Redpact started for any of the given checkouts: refreshed by
// agent events (api/live.ts).
export function useProjectAgents(checkoutIds: string[]): Loaded<AgentRecord[]> & { refresh: () => void } {
  const client = useClient();
  const r = useSWR(checkoutIds.length > 0 ? ["project-agents", ...checkoutIds] : null, async () =>
    (await Promise.all(checkoutIds.map((id) => client.listAgents(id)))).flat(),
  );
  return { ...loaded(r), refresh: () => void r.mutate() };
}

// The review inbox: refreshed on the git timer, and by run, report, merge
// and agent events (api/live.ts).
export function useInbox(projectId: string | undefined): Loaded<Inbox> {
  const client = useClient();
  return loaded(useSWR(projectId ? ["inbox", projectId] : null, () => client.getInbox(projectId!), { refreshInterval: gitRefresh }));
}

// A project's architecture diagram; null until an agent draws one.
export function useDiagram(projectId: string | undefined): Loaded<Diagram | null> {
  const client = useClient();
  return loaded(useSWR(projectId ? ["diagram", projectId] : null, () => client.getDiagram(projectId!)));
}

// A repository's declared tests: read from its settings file on each ask.
export function useRepoTests(repo: string | undefined): Loaded<RepoTests> {
  const client = useClient();
  return loaded(useSWR(repo ? ["repo-tests", repo] : null, () => client.getTests(repo!)));
}

// The names of a repository's local values.
export function useLocalValues(repo: string | undefined): Loaded<string[]> {
  const client = useClient();
  return loaded(useSWR(repo ? ["local-values", repo] : null, () => client.getLocalValues(repo!)));
}

// The machine's config.json, its secrets named only.
export function useMachine(): Loaded<MachineSettings> {
  const client = useClient();
  return loaded(useSWR(["machine"], () => client.getMachine()));
}

// Whether each repository has a settings file, for the sidebar's Set up word.
export function useReposTests(repos: string[]): Loaded<RepoTests[]> {
  const client = useClient();
  return loaded(useSWR(repos.length > 0 ? ["repos-tests", ...repos] : null, () => Promise.all(repos.map((r) => client.getTests(r)))));
}

// Git views: refreshed on a timer, and by merge events (api/live.ts).
export function useRepoGraph(repo: string | undefined): Loaded<RepoGraph> {
  const client = useClient();
  return loaded(useSWR(repo ? ["repo-graph", repo] : null, () => client.getRepoGraph(repo!), { refreshInterval: gitRefresh }));
}

export function useWork(repo: string | undefined): Loaded<WorkBoard> {
  const client = useClient();
  return loaded(useSWR(repo ? ["work", repo] : null, () => client.getWork(repo!), { refreshInterval: gitRefresh }));
}

// Which ways of delivering a worktree's work can be offered: origin, gh and
// the settings change rarely, so they are read once per page.
export function useDeliveryOptions(checkoutId: string): Loaded<DeliveryOptions> {
  const client = useClient();
  return loaded(useSWR(["delivery-options", checkoutId], () => client.getDeliveryOptions(checkoutId), { revalidateOnFocus: false }));
}

// Runs: refreshed by run and test events (api/live.ts).
export function useCheckout(id: string): Loaded<Checkout> {
  const client = useClient();
  return loaded(useSWR(["checkout", id], () => client.getCheckout(id)));
}

// A report: refreshed by report, run and merge events (api/live.ts), and on
// the git timer, since its facts follow commits no event announces. `refresh`
// asks again at once, for when the runtime refused an action because the
// report had changed.
export function useReport(checkoutId: string): Loaded<Report> & { refresh: () => void } {
  const client = useClient();
  const r = useSWR(["report", checkoutId], () => client.getReport(checkoutId), { refreshInterval: gitRefresh });
  return { ...loaded(r), refresh: () => void r.mutate() };
}

// What a version changed from the one before; a version's code is fixed
// once submitted, so it is asked for once. Version 1 has nothing before it.
export function useVersionDiff(checkoutId: string, version: number | undefined): Loaded<VersionDiff> {
  const client = useClient();
  return loaded(
    useSWR(version && version > 1 ? ["version-diff", checkoutId, version] : null, () => client.getVersionDiff(checkoutId, version!), {
      revalidateOnFocus: false,
    }),
  );
}

export function useRun(id: string | null | undefined): Loaded<Run> {
  const client = useClient();
  return loaded(useSWR(id ? ["run", id] : null, () => client.getRun(id!)));
}

// A test's log grows line by line from test.log events and is fetched whole
// again when the run finishes.
export function useRunLog(runId: string, test: string): Loaded<string> {
  const client = useClient();
  return loaded(useSWR(["run-log", runId, test], () => client.getRunLog(runId, test)));
}

// The files a worktree's branch changed since it left the base, uncommitted
// ones included: commits arrive as checkout.changed, saved files only on the
// edit timer.
export function useChanges(checkoutId: string): Loaded<FileChange[]> {
  const client = useClient();
  return loaded(useSWR(["changes", checkoutId], () => client.getChanges(checkoutId), { refreshInterval: editRefresh }));
}

export function useCommitChanges(repo: string, sha: string): Loaded<FileChange[]> {
  const client = useClient();
  return loaded(useSWR(["commit-changes", repo, sha], () => client.getCommitChanges(repo, sha), liveOptions(sha)));
}

export function useTree(repo: string, sha: string): Loaded<string[]> {
  const client = useClient();
  return loaded(useSWR(["tree", repo, sha], () => client.getTree(repo, sha), liveOptions(sha)));
}

export function useFile(repo: string, sha: string, path: string): Loaded<string[] | null> {
  const client = useClient();
  return loaded(useSWR(["file", repo, sha, path], () => client.getFile(repo, sha, path), liveOptions(sha)));
}

// The agents Redpact started for a worktree, and what each said: refreshed
// by agent events, the output grown item by item (api/live.ts).
export function useAgents(checkoutId: string): Loaded<AgentRecord[]> & { refresh: () => void } {
  const client = useClient();
  const r = useSWR(["agents", checkoutId], () => client.listAgents(checkoutId));
  return { ...loaded(r), refresh: () => void r.mutate() };
}

export function useAgentOutput(agentId: string): Loaded<AgentItem[]> {
  const client = useClient();
  return loaded(useSWR(["agent-output", agentId], () => client.getAgentOutput(agentId)));
}
