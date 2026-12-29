---
title: Tests and verdicts
description: How redpact test runs a worktree's tests, judges them and compares failures with the base branch.
---

Agents run tests through Redpact rather than calling the test commands
themselves, so every result is recorded with its log and judged the same
way. You can run the same commands yourself, from inside a worktree.

## Two kinds of run

| Command | Runs | Use it |
| --- | --- | --- |
| `redpact test` | Only the tests the worktree's changes touch | While working: it is quick. |
| `redpact test --full` | Every default test | When the work is done. Only this run can make the verdict `ready`. |
| `redpact test unit lint` | Only the named tests | To repeat one check. |

A change run decides what is touched from each test's `paths`. A test
without `paths` always runs, and a changed file that matches no test's
`paths` makes the run a full run. When a change run cannot tell what is
touched, it runs as a full run and says why. Test settings changed since
the worktree's last full run do that too, even when Git does not track them.

A test outside the `default` list runs only when it is named. When a change
matches its `paths`, the run lists it under `skipped` as `not_default`.

## Pass or fail is the exit code

A test passes when its command exits 0 and fails when it exits with any
other code. Redpact never decides by reading the log. If the command could
not start, could not be run by the shell (exit 126 or 127), timed out or was
canceled, the test is `runner_failed`: that says nothing about the code.

Each run keeps every command's log as evidence. Command output streams to
stderr while the run goes on, and the dashboard's Tests tab shows each run
and its logs. When a test declares `results`, Redpact also names the failed
cases and points at their lines in the log, but the exit code still decides.

## Failures are compared with the base branch

When a test fails, Redpact runs the same command on the base branch (its log
appears as `<name>@base`) and remembers earlier results on the same code.
Each test then gets a state:

| State | Meaning |
| --- | --- |
| `healthy` | Passed. |
| `new_failure` | The base command passed or a failed case is new. |
| `broken_on_base` | The failure is accounted for on the base branch and does not block the change. |
| `flaky` | Has both passed and failed on this same code, with the same environment, services, workspace and local values. |
| `not_compared` | The failure could not be compared with the base branch. |

When the same command fails on two different source trees, Redpact compares
failed cases from their result files. A new failure blocks the change even
if other failures are shared. Without enough case information, the comparison
remains unresolved. The command still fails in all three situations.

## Verdicts

Every run ends in one verdict for the worktree:

| Verdict | When |
| --- | --- |
| `ready` | A full run passed, or failed only on tests that are broken on the base branch too, and the branch merges cleanly. |
| `blocked` | A test is a new failure, or the branch does not merge into the base branch cleanly. |
| `unverified` | Something is unknown: a test did not run to its end, a failure could not be compared, a test is flaky, the code changed during the run, the test settings changed while it was queued, or the run was not a full run. |
| `stale` | The worktree's code, its test settings (even when Git does not track them) or the base branch changed after the run. |

`verdict.reasons` lists why a verdict is not `ready`: `new_failures`,
`conflict`, `not_run`, `not_compared`, `flaky`, `source_changed`,
`settings_changed`, `partial` or `base_moved`.

The verdict belongs to the code that was tested. Committing the tested
changes as they are keeps it; any other edit makes it stale, and a new
`redpact test --full` is needed.

## JSON output

`redpact test` prints one JSON object on stdout; progress and logs go to
stderr. The main fields:

- `ok`: false when the request could not run at all; `error` says why.
- `result`: `passed` or `failed`.
- `scope`: `change`, `full` or `named`.
- `verdict`: `state` and `reasons`, as above.
- `tests[]`: one entry per test with `name`, `command`, `result`,
  `exitCode`, `durationMs`, `state` and, after a comparison, `base`.
- `link`: the run's page in the dashboard.

The full shape is the `TestOutput` type in
[`internal/api/testrun.go`](../internal/api/testrun.go).

## Exit codes

| Exit | Meaning |
| --- | --- |
| 0 | Every selected test passed. |
| 1 | A test failed or could not run to its end: read `tests[]`. |
| 2 | An input or settings problem: read `error.code`. |
| 3 | An environment problem, such as Docker not running, or an internal error. |
| 130 | Interrupted. The run goes on in the runtime; `link` opens it when the run had started. |

## When a test cannot start

If a test is `runner_failed` because a program is missing, run
`redpact doctor`. It checks Git, the programs your tests call, Docker and
the agent CLIs, and prints how to install what is missing. A fresh worktree
may also lack installed dependencies such as `node_modules`.
