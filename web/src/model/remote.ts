import type { RepoGraph } from "../api/types";

function reachable(graph: RepoGraph, from: string[]): Set<string> {
  const parents = new Map(graph.commits.map((c) => [c.sha, c.parents]));
  const seen = new Set<string>();
  const stack = [...from];
  while (stack.length) {
    const s = stack.pop()!;
    if (!seen.has(s) && parents.has(s)) {
      seen.add(s);
      stack.push(...parents.get(s)!);
    }
  }
  return seen;
}

// aheadBehind counts commits reachable from `from` but not `to` (ahead) and
// the reverse (behind), like `git rev-list --left-right --count`.
export function aheadBehind(graph: RepoGraph, from: string, to: string): { ahead: number; behind: number } {
  const a = reachable(graph, [from]);
  const b = reachable(graph, [to]);
  return { ahead: [...a].filter((s) => !b.has(s)).length, behind: [...b].filter((s) => !a.has(s)).length };
}

// remoteOnlyCommits finds commits that remote refs have and no local branch
// has: pushed by someone else and not pulled yet.
export function remoteOnlyCommits(graph: RepoGraph): Set<string> {
  const remote = reachable(
    graph,
    graph.branches.filter((b) => b.remote).map((b) => b.sha),
  );
  const local = reachable(
    graph,
    graph.branches.filter((b) => !b.remote).map((b) => b.sha),
  );
  return new Set([...remote].filter((s) => !local.has(s)));
}

// unpushedCommits finds commits local branches have and no remote ref has:
// not pushed yet. A repository without remote refs has nowhere to push, so
// nothing is marked.
export function unpushedCommits(graph: RepoGraph): Set<string> {
  const remotes = graph.branches.filter((b) => b.remote).map((b) => b.sha);
  if (remotes.length === 0) {
    return new Set();
  }
  const remote = reachable(graph, remotes);
  const local = reachable(
    graph,
    graph.branches.filter((b) => !b.remote).map((b) => b.sha),
  );
  return new Set([...local].filter((s) => !remote.has(s)));
}

// remoteStatus compares a local branch with origin/<branch>. A branch with no
// origin ref was never pushed; ahead then counts commits on no remote at all.
export function remoteStatus(graph: RepoGraph, branch: string): { upstream: string | null; ahead: number; behind: number } {
  const local = graph.branches.find((b) => b.name === branch && !b.remote);
  if (!local) {
    return { upstream: null, ahead: 0, behind: 0 };
  }
  const upstream = graph.branches.find((b) => b.remote && b.name === `origin/${branch}`);
  if (upstream) {
    return { upstream: upstream.name, ...aheadBehind(graph, local.sha, upstream.sha) };
  }
  const onRemote = reachable(
    graph,
    graph.branches.filter((b) => b.remote).map((b) => b.sha),
  );
  const mine = reachable(graph, [local.sha]);
  return { upstream: null, ahead: [...mine].filter((s) => !onRemote.has(s)).length, behind: 0 };
}
