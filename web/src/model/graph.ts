import type { RepoGraph } from "../api/types";

// commitOwners maps each commit that is on a tracked branch but not on the
// base branch to that branch's checkout, so clicking a commit can open it;
// and the head of a branch that was merged into the base.
export function commitOwners(graph: RepoGraph): Map<string, string> {
  const parents = new Map(graph.commits.map((c) => [c.sha, c.parents]));
  const walk = (from: string, stop: Set<string>, visit: (sha: string) => void) => {
    const stack = [from];
    const seen = new Set<string>();
    while (stack.length) {
      const s = stack.pop()!;
      if (seen.has(s) || stop.has(s)) {
        continue;
      }
      seen.add(s);
      visit(s);
      stack.push(...(parents.get(s) ?? []));
    }
  };

  const onBase = new Set<string>();
  const base = graph.branches.find((b) => b.name === graph.base);
  if (base) {
    walk(base.sha, new Set(), (s) => onBase.add(s));
  }

  const owners = new Map<string, string>();
  for (const b of graph.branches) {
    if (b.checkoutId) {
      const id = b.checkoutId;
      walk(b.sha, onBase, (s) => {
        if (!owners.has(s)) {
          owners.set(s, id);
        }
      });
    }
  }
  // A merged branch has no commit off the base left. Its head still opens
  // its checkout, so the report and the delivery stay reachable. The base's
  // own head stays the base's.
  for (const b of graph.branches) {
    if (b.checkoutId && b.sha !== base?.sha && !owners.has(b.sha)) {
      owners.set(b.sha, b.checkoutId);
    }
  }
  return owners;
}
