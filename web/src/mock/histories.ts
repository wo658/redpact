import type { FileChange, GraphBranch, GraphCommit, RepoGraph } from "../api/types";
import { mockFileChange } from "./files";

// History of the repositories no sample agent works in: what people
// committed, so their History page shows a real graph with a merged branch,
// a pushed branch and origin ahead of the local base. shop-api's history is
// built with its worktrees in client.ts.

type Change = [path: string, insertions: number, deletions: number];

interface Entry {
  message: string;
  author: string;
  ago: number;
  files: Change[];
}

interface Spec {
  repoId: string;
  repo: string;
  // Hashes start here, so no two repositories share a commit.
  seed: number;
  // Files every commit has before the commits below change them.
  files: string[];
  main: Entry[];
  // A branch forked after main[from] and merged back as main[mergedAt].
  merged?: { from: number; mergedAt: number; commits: Entry[] };
  // Pushed to origin only: a teammate's branch forked after main[from].
  pushed?: { name: string; from: number; commits: Entry[] };
  // Commits on origin/main the local main has not pulled.
  ahead?: Entry[];
}

const specs: Spec[] = [
  {
    repoId: "5d0b8e13c6aa",
    repo: "billing-api",
    seed: 5000,
    files: [".gitignore", "README.md", "build.gradle.kts", "settings.gradle.kts", "config/application.yml"],
    main: [
      { message: "Initial billing service", author: "dev", ago: 9200, files: [["src/billing/BillingApplication.kt", 24, 0]] },
      { message: "Add invoices table", author: "dev", ago: 8400, files: [["db/migration/V1__invoice.sql", 18, 0]] },
      {
        message: "Create an invoice per captured order",
        author: "minji",
        ago: 7100,
        files: [
          ["src/invoices/InvoiceService.kt", 64, 0],
          ["src/invoices/InvoiceController.kt", 38, 0],
        ],
      },
      { message: "Merge branch 'feat/tax-rates'", author: "dev", ago: 5600, files: [] },
      { message: "Read the VAT rate from the order's country", author: "sora", ago: 4300, files: [["src/tax/TaxRates.kt", 22, 9]] },
      {
        message: "Send invoices by email",
        author: "minji",
        ago: 2900,
        files: [
          ["src/invoices/InvoiceMailer.kt", 47, 0],
          ["config/application.yml", 6, 1],
        ],
      },
      { message: "Bump Kotlin to 2.3", author: "dev", ago: 1500, files: [["build.gradle.kts", 3, 3]] },
    ],
    merged: {
      from: 2,
      mergedAt: 3,
      commits: [
        { message: "Tax rates per country", author: "sora", ago: 6800, files: [["src/tax/TaxRates.kt", 41, 0]] },
        { message: "Round tax half-even", author: "sora", ago: 6100, files: [["src/tax/TaxRates.kt", 8, 4]] },
      ],
    },
    pushed: {
      name: "origin/feat/invoice-pdf",
      from: 5,
      commits: [
        { message: "Render invoices as PDF", author: "minji", ago: 600, files: [["src/invoices/InvoicePdf.kt", 88, 0]] },
        { message: "Attach the PDF to the invoice email", author: "minji", ago: 240, files: [["src/invoices/InvoiceMailer.kt", 14, 3]] },
      ],
    },
    ahead: [{ message: "Credit notes for refunds", author: "sora", ago: 45, files: [["src/invoices/CreditNote.kt", 52, 0]] }],
  },
  {
    repoId: "e72f19c4d830",
    repo: "web",
    seed: 6000,
    files: [".gitignore", "README.md", "package.json", "vite.config.ts", "index.html"],
    main: [
      { message: "Vite and React shell", author: "dev", ago: 10_100, files: [["src/main.tsx", 16, 0]] },
      {
        message: "Product list and detail pages",
        author: "minji",
        ago: 8800,
        files: [
          ["src/pages/ProductList.tsx", 72, 0],
          ["src/pages/ProductDetail.tsx", 58, 0],
        ],
      },
      { message: "Cart in local storage", author: "minji", ago: 7300, files: [["src/cart/cart.ts", 44, 0]] },
      { message: "Merge branch 'feat/checkout-page'", author: "dev", ago: 5200, files: [] },
      { message: "Show order history", author: "sora", ago: 3400, files: [["src/pages/Orders.tsx", 66, 0]] },
      { message: "Fix price formatting for JPY", author: "sora", ago: 1900, files: [["src/format/money.ts", 9, 4]] },
      { message: "Bump Vite to 7", author: "dev", ago: 800, files: [["package.json", 2, 2]] },
    ],
    merged: {
      from: 2,
      mergedAt: 3,
      commits: [
        { message: "Checkout page", author: "minji", ago: 6600, files: [["src/pages/Checkout.tsx", 94, 0]] },
        { message: "Apply a coupon code at checkout", author: "minji", ago: 5900, files: [["src/pages/Checkout.tsx", 28, 6]] },
      ],
    },
    ahead: [
      { message: "Empty cart state", author: "minji", ago: 90, files: [["src/cart/EmptyCart.tsx", 31, 0]] },
      { message: "Track checkout steps", author: "sora", ago: 30, files: [["src/analytics/track.ts", 24, 0]] },
    ],
  },
  {
    repoId: "9b3a6d2e1f47",
    repo: "ledger",
    seed: 7000,
    files: [".gitignore", "README.md", "build.gradle.kts", "settings.gradle.kts", "config/application.yml"],
    main: [
      { message: "Double-entry ledger core", author: "dev", ago: 12_000, files: [["src/ledger/Ledger.kt", 96, 0]] },
      { message: "Accounts and journal tables", author: "dev", ago: 11_000, files: [["db/migration/V1__journal.sql", 26, 0]] },
      { message: "Post a journal entry only when it balances", author: "jun", ago: 9500, files: [["src/ledger/Journal.kt", 54, 0]] },
      { message: "Merge branch 'feat/bank-import'", author: "dev", ago: 7000, files: [] },
      { message: "Daily balance snapshot", author: "jun", ago: 4600, files: [["src/ledger/Snapshot.kt", 61, 0]] },
      { message: "Reconcile imported payments by reference", author: "jun", ago: 2100, files: [["src/bank/Reconciler.kt", 77, 0]] },
    ],
    merged: {
      from: 2,
      mergedAt: 3,
      commits: [
        { message: "Import statements from the mock bank", author: "jun", ago: 8900, files: [["src/bank/StatementImport.kt", 83, 0]] },
        { message: "Skip statement lines already imported", author: "jun", ago: 8100, files: [["src/bank/StatementImport.kt", 17, 5]] },
      ],
    },
    pushed: {
      name: "origin/fix/fx-rounding",
      from: 5,
      commits: [{ message: "Round FX conversions per line, not per entry", author: "jun", ago: 300, files: [["src/ledger/Fx.kt", 19, 7]] }],
    },
  },
];

interface Built {
  graph: RepoGraph;
  changes: Map<string, Change[]>;
  // Each commit's files, its own and those of the commits before it.
  trees: Map<string, Map<string, string[]>>;
}

// hash makes a deterministic 40-character SHA from n, as client.ts does.
const hash = (n: number) =>
  [1, 2, 3, 4, 5].map((k) => (Math.imul(n * 2654435761 + k * 40503, 2246822519) >>> 0).toString(16).padStart(8, "0")).join("");

function build(spec: Spec, ago: (min: number) => string): Built {
  const commits: GraphCommit[] = [];
  const changes = new Map<string, Change[]>();
  let n = spec.seed;
  const add = (e: Entry, parents: string[]): string => {
    const sha = hash(n++);
    commits.push({ sha, message: e.message, author: e.author, at: ago(e.ago), verdict: null, parents });
    changes.set(sha, e.files);
    return sha;
  };
  const chain = (entries: Entry[], from: string): string[] => {
    const shas: string[] = [];
    let parent = from;
    for (const e of entries) {
      parent = add(e, [parent]);
      shas.push(parent);
    }
    return shas;
  };

  const main: string[] = [];
  spec.main.forEach((e, k) => {
    const parents = k === 0 ? [] : [main[k - 1]];
    if (spec.merged && k === spec.merged.mergedAt) {
      parents.push(chain(spec.merged.commits, main[spec.merged.from]).at(-1)!);
    }
    main.push(add(e, parents));
  });
  const branches: GraphBranch[] = [{ name: "main", sha: main.at(-1)!, checkoutId: null, remote: false }];
  const origin = spec.ahead ? chain(spec.ahead, main.at(-1)!).at(-1)! : main.at(-1)!;
  branches.push({ name: "origin/main", sha: origin, checkoutId: null, remote: true });
  if (spec.pushed) {
    const head = chain(spec.pushed.commits, main[spec.pushed.from]).at(-1)!;
    branches.push({ name: spec.pushed.name, sha: head, checkoutId: null, remote: true });
  }

  // A commit's tree: the base files, then every change on its ancestry.
  const byId = new Map(commits.map((c) => [c.sha, c]));
  const trees = new Map<string, Map<string, string[]>>();
  const treeOf = (sha: string): Map<string, string[]> => {
    const known = trees.get(sha);
    if (known) {
      return known;
    }
    const c = byId.get(sha)!;
    const files = new Map<string, string[]>();
    if (c.parents.length === 0) {
      for (const path of spec.files) {
        files.set(path, mockFileChange(path, 12, 0).new!);
      }
    }
    for (const p of c.parents) {
      for (const [path, lines] of treeOf(p)) {
        files.set(path, lines);
      }
    }
    for (const [path, ins, del] of changes.get(sha)!) {
      files.set(path, mockFileChange(path, ins, del).new!);
    }
    trees.set(sha, files);
    return files;
  };
  commits.forEach((c) => treeOf(c.sha));

  commits.sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
  return { graph: { repoId: spec.repoId, repo: spec.repo, base: "main", commits, branches, truncated: false }, changes, trees };
}

// mockHistories builds every such repository's history, its times from ago.
export function mockHistories(ago: (min: number) => string): Map<string, Built> {
  return new Map(specs.map((s) => [s.repoId, build(s, ago)]));
}

export function commitChanges(b: Built, sha: string): FileChange[] | null {
  const files = b.changes.get(sha);
  return files ? files.map(([path, ins, del]) => mockFileChange(path, ins, del)) : null;
}
