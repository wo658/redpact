---
title: Redpact
description: Local test runs and merge reports for coding-agent worktrees.
---

Redpact runs each agent worktree's existing test commands against isolated
dependencies. It compares failures with the base branch and records the logs
and verdict in a work report. You review the report on the Git graph, then
ask Redpact to merge the branch.

![The Redpact dashboard: the Git graph of agent worktrees, a ready branch's work report and its Ask chat, its passing tests and changes, and the Agents page](./images/dashboard-light.gif)

## What Redpact does

- **Runs your tests as they are.** Redpact runs the commands your project
  already has: unit tests, linters, type checks, builds. A test passes or
  fails by its exit code. There is no test DSL.
- **Gives each worktree its own dependencies.** The services a test names,
  such as a database or a broker, are started per worktree from container
  snapshots, so agents working in parallel do not share data.
- **Puts failures in context.** A failed test is also run on the base
  branch, so you can tell what the branch broke from what was already
  broken.
- **Keeps evidence.** Every run keeps its log, and only a run of every
  default test can make a branch `ready`.
- **Stays local.** Redpact runs on your machine and only drives the
  `claude` or `codex` CLI you are already signed in to. It needs no API key
  and no CI service.

## How it works

```mermaid
flowchart LR
  A[Agent works<br>in a worktree] --> B[redpact test]
  B --> C[Lease services<br>from snapshots]
  C --> D[Run the project's<br>test commands]
  D --> E[Compare failures<br>with the base branch]
  E --> F[Work report<br>logs + verdict]
  F --> G[You review it<br>on the Git graph]
  G -->|request merge| H[Redpact's merge agent<br>integrates the branch]
```

1. A coding agent works in a Git worktree and runs `redpact test` while it
   works, and `redpact test --full` when it is done.
2. Redpact starts the services the tests need, runs the commands, compares
   any failure with the base branch and prints a JSON verdict the agent acts
   on.
3. The agent submits a work report with `redpact result`.
4. You read the report in the dashboard, next to the branch's tests and
   changes, and either ask for changes or ask Redpact to merge it.

Asking Redpact to merge is the decision: there is no separate approval step.
Only Redpact writes to Git on the agents' behalf, and the agents it starts
never get a sandbox bypass flag.

## What Redpact is not

- Not a CI service: it runs on your machine, in your worktrees.
- Not a test framework or DSL: it runs the commands you already have.
- Not an MCP server, and it never calls an LLM API with a key of its own.
  Agents use Redpact through a skill and its command line.

## Next steps

- [Install Redpact](./installation.md)
- [Connect a repository](./connect.md)
- [Write the settings](./settings.md)
- [Run tests and read the verdict](./tests.md)
- [Review work reports and merge](./reports.md)

To see a configured project first, try the
[Kotlin demo](https://github.com/wo658/redpact-demo-kotlin#run-with-redpact).
