import { useMemo } from "react";
import { useRepoGraph, useWork } from "../../api/queries";
import type { GraphBranch, GraphCommit, RepoGraph, WorkBoard, WorkItem } from "../../api/types";
import { layoutCommits, type LaidOutRow } from "../../model/commitLayout";
import { commitOwners } from "../../model/graph";
import { remoteOnlyCommits, unpushedCommits } from "../../model/remote";
import { scopeTo, withWorkingChanges, wipOwner } from "../../model/worktreeGraph";

// The graph's data: the repository graph and the work board, laid out into
// rows. Like a Git client, each dirty worktree gets a "working changes" row,
// and the graph can be scoped to one worktree.
export interface CommitGraphData {
  graph: RepoGraph;
  board: WorkBoard;
  rows: (LaidOutRow & { commit: GraphCommit; wip?: WorkItem })[];
  lanes: number;
  owner: (sha: string) => WorkItem | undefined;
  heads: (sha: string) => GraphBranch[];
  itemOf: (checkoutId: string | null) => WorkItem | undefined;
  // Commits only on a remote ref, e.g. teammates' pushes not pulled yet.
  onlyOnRemote: (sha: string) => boolean;
  // Commits on a local branch that no remote ref has yet.
  unpushed: (sha: string) => boolean;
}

export function buildGraphData(graph: RepoGraph, board: WorkBoard, reuseLanes: boolean, scope: string | null): CommitGraphData {
  const items = new Map(board.items.map((w) => [w.checkoutId, w]));
  let g = withWorkingChanges(graph, board.items);
  if (scope) {
    g = scopeTo(g, scope);
  }
  const base = g.branches.find((b) => b.name === g.base);
  const laid = layoutCommits(g.commits, base ? [base.sha] : [], { reuse: reuseLanes });
  const bySha = new Map(g.commits.map((c) => [c.sha, c]));
  const owners = commitOwners(g);
  const owner = (sha: string) => items.get(wipOwner(sha) ?? owners.get(sha) ?? "");
  const remoteOnly = remoteOnlyCommits(g);
  const notPushed = unpushedCommits(graph);

  // A branch's label sits on its working-changes row when it has one, as the
  // branch pill does inside a Git client's WIP row.
  const heads = new Map<string, GraphBranch[]>();
  for (const b of g.branches) {
    const at = b.checkoutId && bySha.has(`wip:${b.checkoutId}`) ? `wip:${b.checkoutId}` : b.sha;
    heads.set(at, [...(heads.get(at) ?? []), b]);
  }
  return {
    graph: g,
    board,
    rows: laid.map((r) => {
      const id = wipOwner(r.sha);
      return { ...r, commit: bySha.get(r.sha)!, wip: id ? items.get(id) : undefined };
    }),
    lanes: Math.max(1, ...laid.map((r) => r.lanes)),
    owner,
    heads: (sha) => heads.get(sha) ?? [],
    itemOf: (id) => (id ? items.get(id) : undefined),
    onlyOnRemote: (sha) => remoteOnly.has(sha),
    unpushed: (sha) => notPushed.has(sha),
  };
}

// useGraphData loads one repository's graph (by id) with the work board.
export function useGraphData(repo: string | undefined, reuseLanes: boolean, scope: string | null) {
  const graph = useRepoGraph(repo);
  const work = useWork(repo);
  const d = useMemo(
    () => (graph.data && work.data ? buildGraphData(graph.data, work.data, reuseLanes, scope) : undefined),
    [graph.data, work.data, reuseLanes, scope],
  );
  return { d, loading: graph.loading || work.loading, error: graph.error ?? work.error };
}

// selectRowFor picks the row that stands for a worktree: its working changes
// if it has any, otherwise its branch head.
export function selectRowFor(d: CommitGraphData, w: WorkItem): string | undefined {
  return w.uncommitted ? `wip:${w.checkoutId}` : d.graph.branches.find((b) => b.checkoutId === w.checkoutId)?.sha;
}

// pickRow is the row the details pane shows: the selection while it is still
// a row, otherwise the newest worktree row, then the base branch's head, so
// the pane is never empty while the graph has commits.
export function pickRow(d: CommitGraphData, selected: string | undefined): string | undefined {
  const shown = (sha: string | undefined) => d.rows.some((r) => r.sha === sha);
  if (shown(selected)) {
    return selected;
  }
  const head = d.graph.branches.find((b) => b.name === d.graph.base)?.sha;
  return d.rows.find((r) => d.owner(r.sha))?.sha ?? (shown(head) ? head : d.rows[0]?.sha);
}
