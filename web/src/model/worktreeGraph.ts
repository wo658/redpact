import type { GraphCommit, RepoGraph, WorkItem } from "../api/types";

// Git-client style views of the repo graph: a "working changes" row per dirty
// worktree, and a view scoped to one worktree.

const WIP = "wip:";

// wipOwner returns the checkout a working-changes row belongs to, or null for
// a real commit.
export function wipOwner(sha: string): string | null {
  return sha.startsWith(WIP) ? sha.slice(WIP.length) : null;
}

// withWorkingChanges adds a row on top of each dirty worktree's branch, as if
// the uncommitted changes were the next commit.
export function withWorkingChanges(graph: RepoGraph, items: Pick<WorkItem, "checkoutId" | "uncommitted">[]): RepoGraph {
  const heads = new Map(graph.branches.filter((b) => b.checkoutId).map((b) => [b.checkoutId!, b.sha]));
  const times = new Map(graph.commits.map((c) => [c.sha, Date.parse(c.at)]));
  const wip: GraphCommit[] = items.flatMap((w) => {
    const head = heads.get(w.checkoutId);
    if (!w.uncommitted || !head) {
      return [];
    }
    // Nobody is named: Redpact cannot tell who edits a worktree.
    // The row must stay above its parent: a file last written before the
    // head commit (edited, then left out of it) would otherwise sort below.
    const after = (times.get(head) ?? 0) + 1;
    const at = new Date(Math.max(Date.parse(w.uncommitted.at), after)).toISOString();
    return [{ sha: WIP + w.checkoutId, parents: [head], message: "Working changes", author: "", at, verdict: null }];
  });
  const commits = [...wip, ...graph.commits].toSorted((a, b) => Date.parse(b.at) - Date.parse(a.at));
  return { ...graph, commits };
}

// scopeTo keeps what one worktree's review needs: the base branch and that
// worktree's branch, their origin refs, and its working-changes row.
export function scopeTo(graph: RepoGraph, checkoutId: string): RepoGraph {
  const parents = new Map(graph.commits.map((c) => [c.sha, c.parents]));
  const keep = new Set<string>();
  const walk = (from: string) => {
    const stack = [from];
    while (stack.length) {
      const s = stack.pop()!;
      if (!keep.has(s) && parents.has(s)) {
        keep.add(s);
        stack.push(...parents.get(s)!);
      }
    }
  };
  const own = graph.branches.find((b) => b.checkoutId === checkoutId)?.name;
  const kept = new Set([graph.base, `origin/${graph.base}`, ...(own ? [own, `origin/${own}`] : [])]);
  const branches = graph.branches.filter((b) => kept.has(b.name));
  branches.forEach((b) => walk(b.sha));
  walk(WIP + checkoutId);
  return { ...graph, branches, commits: graph.commits.filter((c) => keep.has(c.sha)) };
}
