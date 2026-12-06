// Line diff for the review screen: the changes a merge would bring, grouped
// into hunks with a few lines of context like `git diff`.

export type DiffLine =
  | { kind: "ctx"; text: string; oldNo: number; newNo: number }
  | { kind: "del"; text: string; oldNo: number }
  | { kind: "add"; text: string; newNo: number };

export interface Hunk {
  oldStart: number;
  newStart: number;
  lines: DiffLine[];
}

const CONTEXT = 3;

// allLines walks both versions along their longest common subsequence.
function allLines(a: string[], b: string[]): DiffLine[] {
  const n = a.length;
  const m = b.length;
  // lcs[i][j]: length of the LCS of a[i:] and b[j:].
  const lcs = Array.from({ length: n + 1 }, () => Array.from<number>({ length: m + 1 }).fill(0));
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      lcs[i][j] = a[i] === b[j] ? lcs[i + 1][j + 1] + 1 : Math.max(lcs[i + 1][j], lcs[i][j + 1]);
    }
  }
  const out: DiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < n || j < m) {
    if (i < n && j < m && a[i] === b[j]) {
      out.push({ kind: "ctx", text: a[i], oldNo: i + 1, newNo: j + 1 });
      i++;
      j++;
    } else if (j < m && (i >= n || lcs[i][j + 1] > lcs[i + 1][j])) {
      out.push({ kind: "add", text: b[j], newNo: j + 1 });
      j++;
    } else {
      out.push({ kind: "del", text: a[i], oldNo: i + 1 });
      i++;
    }
  }
  return out;
}

// lineDiff returns hunks; a null side is a file that does not exist there.
export function lineDiff(old: string[] | null, now: string[] | null): Hunk[] {
  const lines = allLines(old ?? [], now ?? []);
  const changed = lines.flatMap((l, k) => (l.kind === "ctx" ? [] : [k]));
  if (changed.length === 0) {
    return [];
  }

  // Changes closer than twice the context share a hunk.
  const groups: [number, number][] = [];
  for (const k of changed) {
    const last = groups[groups.length - 1];
    if (last && k - last[1] <= CONTEXT * 2 + 1) {
      last[1] = k;
    } else {
      groups.push([k, k]);
    }
  }

  return groups.map(([first, last]) => {
    const from = Math.max(0, first - CONTEXT);
    const to = Math.min(lines.length - 1, last + CONTEXT);
    const slice = lines.slice(from, to + 1);
    const before = lines.slice(0, from);
    const oldBefore = before.filter((l) => l.kind !== "add").length;
    const newBefore = before.filter((l) => l.kind !== "del").length;
    const hasOld = slice.some((l) => l.kind !== "add");
    const hasNew = slice.some((l) => l.kind !== "del");
    return {
      oldStart: hasOld ? oldBefore + 1 : oldBefore,
      newStart: hasNew ? newBefore + 1 : newBefore,
      lines: slice,
    };
  });
}
