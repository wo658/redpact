// layoutCommits assigns Git graph lanes for commits listed newest first, the
// way `git log --graph` and VS Code Git Graph do. The same rows drive the
// vertical view (row = y) and the horizontal view (row = x).

export interface LaidOutRow {
  sha: string;
  // Lane of this commit's node.
  col: number;
  // Lines to the next row: from a lane at this row to a lane at the next.
  edges: { from: number; to: number }[];
  // Lanes in use at this row, for sizing.
  lanes: number;
}

// reserve lists branch heads (base branch first) that keep the leftmost lanes
// from the top, so the base branch stays in lane 0.
export function layoutCommits(
  commits: { sha: string; parents: readonly string[] }[],
  reserve: string[] = [],
  opts: { reuse?: boolean } = {},
): LaidOutRow[] {
  // lanes[i] is the commit that lane i is waiting to reach.
  let lanes: (string | null)[] = [...reserve];
  // Without reuse every new branch opens a lane no branch used before, which
  // a horizontal view needs to label each lane with one branch.
  let used = lanes.length;
  const freeLane = (except = -1) => {
    if (opts.reuse === false) {
      used += 1;
      while (lanes.length < used - 1) {
        lanes.push(null);
      }
      return used - 1;
    }
    const i = lanes.findIndex((v, k) => v === null && k !== except);
    return i < 0 ? lanes.length : i;
  };

  const rows = commits.map((commit) => {
    let col = lanes.indexOf(commit.sha);
    if (col < 0) {
      col = freeLane();
    }
    // Every lane waiting for this commit ends here.
    lanes = lanes.map((v) => (v === commit.sha ? null : v));
    lanes[col] = commit.parents[0] ?? null;
    const opened: number[] = [];
    for (const p of commit.parents.slice(1)) {
      let i = lanes.indexOf(p);
      if (i < 0) {
        i = freeLane(col);
        lanes[i] = p;
      }
      opened.push(i);
    }
    const width = lanes.length;
    while (lanes.length && lanes[lanes.length - 1] === null) {
      lanes.pop();
    }
    return { sha: commit.sha, col, opened, after: [...lanes], lanes: Math.max(width, col + 1) };
  });

  return rows.map((r, i) => {
    const next = rows[i + 1];
    const edges = next
      ? r.after.flatMap((v, lane) =>
          v === null
            ? []
            : [
                {
                  // Lines leaving the node start at the node's lane.
                  from: lane === r.col || r.opened.includes(lane) ? r.col : lane,
                  to: v === next.sha ? next.col : lane,
                },
              ],
        )
      : [];
    return { sha: r.sha, col: r.col, edges, lanes: r.lanes };
  });
}
