# Agent instructions

## Product

Redpact is a local tool for agent worktrees. It leases isolated copies of
dependencies (container snapshots), starts the services and the app a test
names in `uses`, runs the project's own test commands in the worktree, judges
each by its exit code, keeps its log as evidence, compares failures with the
base branch and produces a rule-based verdict. Humans review work reports on the Git graph
and merge the branch from there; a Redpact-spawned merge agent integrates it.

Out of scope: MCP servers, API-key LLM calls (Redpact only runs the user's
logged-in `claude` or `codex` CLI), test DSLs, CI SaaS.

Rules not to undo (change the line here in the same commit if you must):

- A test passes or fails by its exit code alone. Never judge it by parsing its
  log; result files only describe failed cases.
- There is no separate approval step: asking Redpact to merge is the decision.
- Only a full run can make the verdict `ready`.
- Redpact never gives the agents it starts a sandbox bypass flag, and only
  Redpact writes to Git on their behalf.
- A person's local values and tokens never reach agents, the repository or
  logs.
- HTML an agent writes is shown only in a sandboxed iframe under a CSP.
- Keep no design documents or copies of the current spec. Code, `schema/`
  descriptions, tests and `skills/` are the source of truth; write the why in
  comments, commit messages and pull requests.

## Layout

```text
cmd/redpact/          single binary: runtime, CLI and embedded web UI
internal/domain/      pure rules (functional core): no I/O, standard library only
internal/app/         use-case flows: depend on domain and on small interfaces they declare
internal/infra/       talks to the outside world: Docker, git, processes, files, result parsers
internal/transport/   entry points: HTTP API, SSE, CLI
web/                  React + TypeScript UI, embedded with go:embed
skills/               agent skills, embedded in the binary
schema/               JSON Schema: single source for settings and output
```

Rules:

- Layer folders only group packages; do not put `.go` files directly in them.
- Package names are single nouns so calls read well (`evidence.Decide`).
- Direction: transport → app → domain. `app` never imports `infra`; it declares
  the interfaces it needs and `cmd/redpact` wires the concrete `infra` types.
- `infra` never imports `app` or `transport`. `domain` imports no other layer.
- Time and random IDs are passed in from the shell, never read inside `domain`.
- depguard in `.golangci.yml` enforces the import rules; `scripts/check.sh`
  runs it.

## Language

Write code, comments, documentation, commit messages and UI copy in English.
Commit subjects follow Conventional Commits (`feat: …`, `fix(runner): …`):
the release number is read from them. CONTRIBUTING.md lists the types and
what each one releases.
This repository is public open source.

The local `notes/` folder may contain private planning documents. It is
excluded from Git. Never commit it, copy its text into tracked files or link to
it from tracked files.

## Tests

- Write the test first and observe a real assertion failure before implementing.
- Prefer table-driven tests. `domain` packages must be testable without Docker.
- Build the local workspace image once per Docker engine with
  `docker build -t redpact-dev:go1.26.5-node24 .redpact`.
- Run the checks through Redpact, from inside the worktree you are changing,
  and follow `redpact guide`. `.redpact/settings.json` declares them: `go vet`,
  golangci-lint (pinned in `tools/go.mod`, settings in `.golangci.yml`, which
  also checks gofmt), `go test` and the web checks: Oxfmt, Oxlint, `tsc` and
  Vitest (`npm run check` in `web/`). Use `redpact test` while you work and
  `redpact test --full` before finishing a change:

```bash
redpact test --full
```

- When the full run passes, submit a work report with
  `redpact result --summary "<what and why>"`. Do not merge the branch
  yourself: a person reviews the report and asks Redpact to merge it.
- When you hand work to a subagent in its own worktree, tell it to do the
  same in that worktree: run the tests through Redpact and submit a work
  report. Do not merge its branch into yours; each branch goes through its
  own report.
- `scripts/check.sh` runs the same checks without Redpact. The pre-commit
  hook in `.githooks/` runs it. Enable it once per clone with
  `git config core.hooksPath .githooks`.
- Ignore an error only on purpose and say so: `_ = f()` for best-effort calls,
  or `//nolint:<linter> // reason` when the linters disagree.

## Style

Use braces for every control-flow body, return early instead of `else` after a
return, keep functions focused and comments short, explaining why rather than
what.
