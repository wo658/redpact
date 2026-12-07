# Redpact web UI

The Git client the runtime serves on localhost: the project's repositories,
the agents' worktrees on the commit graph, and each worktree's tests and
delivery. React, TypeScript and Tailwind, built with Vite and embedded in the
binary.

```bash
npm install
npm run dev        # mock data on http://localhost:5173
VITE_API=http npm run dev   # talk to a running runtime instead
npm run build:demo # the hosted demo: mock data under /demo/, in dist-demo
npm test
npm run typecheck
npm run lint       # Oxlint, warnings fail
npm run format     # Oxfmt rewrites files; format:check only reports
npm run check      # all of the above, as scripts/check.sh runs it
```

Linting and formatting follow Vercel's current repositories (SWR, the AI SDK,
Turborepo): Oxlint with an explicit rule list in `.oxlintrc.json` and Oxfmt in
`.oxfmtrc.json`. Turn a rule off only for one line, with
`// oxlint-disable-next-line <rule>` and a comment that says why.

## Layout

```text
src/
  main.tsx          picks the client (mock or HTTP) and renders App
  App.tsx           the Git client, filling the window
  api/              the runtime contract: Client, wire types, ClientProvider;
                    queries.ts holds the SWR hooks screens load data with,
                    live.ts the events that refresh them
  mock/             an in-memory Client for development and tests
  model/            pure functions over api types, each with a table test
  ui/               shared parts: pane bars, splitters, code and file views, chips
  features/
    shell/          the window: sidebar, repository tabs, details pane; composes the rest
    graph/          the commit graph and the data behind it
    commit/         one commit's fields and files
    changes/        a commit's changed files beside a diff
    files/          the repository tree at a commit
    tests/          a worktree's last run: its test commands and their logs
    report/         a worktree's work report: summary, facts, change requests
    deliver/        merging a worktree's branch: the request, its progress and outcome
    settings/       app and project settings, text size
```

## Rules

`src/architecture.test.ts` checks these on every import:

- `model` imports only `api` types. No React, no I/O.
- `api` imports nothing else in `src`.
- `ui` imports `model`, `api` types and other `ui` parts. It loads no data.
- A feature imports `api`, `model` and `ui`, never another feature. Only
  `shell` composes features. A feature needs something from another one: move
  it to `ui` or `model`, or let `shell` pass it as a prop.
- Only `main.tsx` and tests load `mock`, so a runtime build does not carry it.

Files that export one component are named after it (`TestsPane.tsx`); files
with several related exports use a lowercase name (`deliver.tsx`).

## The API

`api/client.ts` mirrors the routes in `internal/transport/api`. Calls with no
route there yet are marked `draft` in the `Client` interface; their paths
follow the Go side once it decides them. Wire fields the runtime does not send
yet are marked as drafts in `api/types.ts`.
