# Redpact commands and their answers

Unless noted below, a command prints one JSON object on stdout; progress and logs go to
stderr. An answer is a resource, or `"ok": false` with `error.code` and
`error.message` ([errors.md](errors.md)).

## `redpact status`

```json
{"ok": true, "worktree": "/path/to/worktree",
 "settings": {"found": true, "valid": true, "tests": ["unit"], "warnings": []}}
```

`settings.found` is false when `.redpact/settings.json` is missing, both here
and in the repository's main worktree, whose file a worktree without its own
uses;
`settings.valid` is false when it cannot be used. When `ok` is false, `error`
says why. Status never runs tests. For a workspace session, `services` lists running
services by name and maps each container TCP port to its host address, and
`stoppedServices` names those stopped with their data; the
next run that uses them starts them again.

Once the worktree has a work report, status adds `report`: `state`,
`version` and `changeRequests`, what Redpact asked of the branch after a
merge that did not land and no new summary has answered yet, and
`delivery` while the work is being merged or after that ended (see Work report below).

## `redpact test` output

- `ok`: false when the request could not run at all; then only `error`
  (`code`, `message`) is present.
- `result`: `passed` when every selected test passed, otherwise `failed`.
- `scope`: `change` (the tests your changes touch), `full` (every default
  test) or `named`. A change run that cannot tell what is touched runs as
  `full` and says why in `escalated`: `unmatched_change` (a changed file
  matches no test's `paths`), `settings_changed` (the test settings changed)
  or `no_base`. `skipped[]` lists the tests it left out with a `reason`:
  `unaffected` (no changed file matches its `paths`) or `not_default` (your
  changes match its `paths`, but only `redpact test <name>` runs it, not even
  a full run: run it, and tell the user its result. One refused with
  `not_supported` cannot run yet: tell the user that nothing tested those
  changes).
- `verdict.state`: `ready`, `blocked`, `stale` or `unverified`.
  `verdict.reasons` explains anything but `ready`: `new_failures` (a command or case
  newly fails here), `conflict` (the branch does not
  merge into the base branch cleanly; `conflicts` lists the paths: merge the
  base branch into yours, resolve them, commit and run again), `not_run` (a
  test did not run to its end), `not_compared` (a failure could not be
  compared with the base branch), `flaky` (a test failed that has also passed
  on this same code) or `source_changed` (the code changed while the tests
  ran: run again without editing meanwhile), `settings_changed` (the test
  settings changed after the run was asked for, even if Git does not track
  them: run again) or
  `partial` (not a full run).
- `tests[]`: one entry per test with `name`, `command`, `result`, `exitCode`
  and `durationMs`.
- `tests[].state`: what the result means next to the base branch. Redpact
  runs each failed command on the base branch too (its log is on stderr as
  `<name>@base`) and remembers earlier results on the same code. Results
  count together only when the test's environment, services, workspace and
  local values were the same as well:
  - `healthy`: passed.
  - `new_failure`: the base command passed or a failed case is new.
    Fix the new failure.
  - `broken_on_base`: the base accounts for the failures. They do not count
    against the verdict. Tell the user; fix it only if
    that is your task.
  - `flaky`: both passed and failed on this same code. Run again; if it keeps
    changing, tell the user.
  - `not_compared`: the base result is unavailable or the same command
    failed on different source trees without enough case information to
    compare the failures. Treat it as yours.
- `tests[].base`: the command's result on the base branch. `tests[].runs`:
  how often it ran on this same code. `base`: the base branch and commit.
  `mergeBase`: the commit a change run counted the changes from.
- `tests[].result`: `passed` when the command exited 0, `failed` when it
  exited with any other code, `runner_failed` when it did not run to its end.
- When `result` is `failed`, read that test's log on stderr: it is the
  command's own output and says what broke, whether a test, the build or a
  lint rule.
- `tests[].cases`: when the test has a `results` setting, its failed cases
  with `suite`, `name`, `message` and `log` (the lines of the test's log that
  hold the case's output, written after the command's own). After a compared
  failure each case has `state` `new_failure` (yours to fix) or
  `broken_on_base`, counted over all failed cases in `newFailures` and
  `baseFailures`; both are present, even when zero, only when the cases
  were compared. `caseCounts` counts every case. The exit code still
  decides `result`.
- `tests[].detail`: set when `result` is `runner_failed`, meaning the command
  could not start, the shell could not run it (exit 126 or 127: a program is
  missing or not executable), it timed out or was canceled. Its exit code
  says nothing about the code. For a missing program, run
  `redpact doctor`; a fresh worktree may also lack installed dependencies
  such as `node_modules`.
- `warnings`: settings that work but should be written differently.
- `id`, `checkoutId`, `status`, `startedAt`, `finishedAt`: the run and the
  worktree it belongs to. `source` is the commit and a hash of uncommitted
  changes at the start and end of the run. `link` opens the run in the web
  UI. None of them needs action.

## Work report

`redpact result` without a flag prints the report: `state` (`draft`,
`review`, `merging`, `merged`, `merge_failed`, `pr_open`), `version`,
`summary` (`format`, and `stale` once the code changed after it), `facts`,
`changeRequests` and `delivery`. It exits 0 whatever the state.

Work is delivered by Redpact, not by you. A person who read the report asks
Redpact to merge it, or to open a pull request; Redpact merges the branch in
a worktree of its own and moves the target branch, or pushes the branch and
opens the pull request on GitHub. When the target moved since your branch
left it, a local merge runs the default tests on the merged code first and
is refused if it broke a test that passes on the target; otherwise your full
run is the evidence. For a pull request Redpact pushes only a branch that
already holds `origin/<target>`; it merges that in itself only where
`delivery.conflicts` is `review`. When the user says
the work goes out as a pull request, bring your branch up to date first: fetch
origin, merge `origin/<target>` into your branch, resolve any conflicts and
commit before `redpact test --full`, so
the code people review on GitHub is the code your run tested. Unless the
user directly asks you to, never merge your branch into its target, push it or
otherwise deliver the work yourself. Never ask the runtime to.

A person can also deliver a branch that has no report: its `delivery` then
comes with `version` 0, and a local merge always tests the merged code first.

What each delivery means (`none` until a person asks for one):

- `merging`: the merge is running on the commit the person asked for.
- `merged`: the work is on `delivery.into`.
- `pr_open`: a pull request is open at `delivery.url`; people review and
  merge it on GitHub.
- `resolved` (the report is back in `review`): Redpact's merge agent wrote
  code to merge the target, and that merge is now your branch's head
  (`delivery.commit`; `resolutions` lists them). Nothing was delivered: a
  person reads it and asks again. The summary still covers the work, so
  submit nothing unless they ask for changes; then work on from that head
  and never drop the merge.
- `merge_failed`: nothing was merged; `delivery.reason` and
  `delivery.detail` say why, and a change request (`"by": "redpact"`)
  names what the branch must change when the code is the cause
  (`conflict`, `tests_failed`, `agent_failed`, `agent_overreach`,
  `uncommitted`, `base_not_merged`). Any change goes through a new full
  run and a new summary, which a person reviews again. After
  `target_moved`, `target_dirty` or `canceled` the code is not the cause.
  After `stale` the code or the summary moved on
  while the merge waited. After `remote_diverged`, `push_failed`,
  `gh_failed`, `pr_closed` or `internal` the remote or Redpact failed;
  what happens to the branch is the user's call.

- A merge is bound to the commit the worktree held when the person asked for
  it. A commit after that ends the merge with `stale`, so leave the code as
  it is while it is being merged. Changes that are not committed do not change
  the report and are never merged.
- Never write to the data folder or call the
  runtime to change a report: merging is the person's decision.
- A summary does not change the verdict. Do not submit one in place of
  fixing a failed test.

## Releasing a worktree

A repository that runs its tests in containers keeps a workspace volume per
worktree: its files and build output, so the next run only copies what
changed. Leave a session in place after submitting the report so the
reviewer can use its services. Redpact cleans it up after merge. To end
a session early, run `redpact release` in its worktree. With `keep: "run"`, release the volume when the task and report are done.

It prints `ok`, `worktree`, `checkoutId`, `containers` and `volumes`, the
containers and volumes it removed; both are empty when there was nothing to
release, as in a repository that runs its tests on the host. It refuses with `busy` while a
test run of the worktree is queued or running: wait for the run, then
release. When only some removals worked, `error.code` is `partial` and
`failed` lists what is left; run it again.
Releasing loses nothing the report rests on. If you work in the worktree
again, the next `redpact test` copies the files afresh. Redpact also removes
a volume on its own once its worktree is gone or no run used it for 7 days.

## `redpact doctor`

Checks git, the programs the declared tests call, Docker and the agent CLIs,
and prints how to install what is missing. `--json` prints `ok` and
`checks[]` (`name`, `level` of `ok`, `error` or `warning`, `detail`,
`install`). `ok` is false only when a check is an `error`; Docker and the
agent CLIs are at most a `warning`. `unchecked` says why the tests' programs
were not checked, as in a repository without settings. Run it when a test
cannot start because a program is missing.
Show its `install` lines to the user; never run them yourself.

## Exploratory HTTP checks

When you want a reviewable record of requests to a running application,
run `redpact explore start "<question>"` in its worktree. Send requests only
to the app under test on this machine, or to an address the user named. Use
`redpact explore curl [options] URL` for each request you choose to record.
It accepts a single HTTP(S) URL, method (`-X`), headers (`-H`), literal
body (`-d`, `--data-raw`, `--json`) and response headers (`-i`).
Read the response before choosing the next request. End with
`redpact explore finish --result pass --note "<what you observed>"`.
Use `fail` for a failed expectation or omit the result for an observation.
`explore curl` writes the response body to stdout, so explore prints no
JSON: its errors are plain text on stderr, and it exits 2 when the command
was called wrongly (for example `curl` before `start`, or a URL that is not
HTTP) and 1 when a recorded request failed.
The Tests tab shows the session after refresh. Headers and query strings
stay out of the record. Body previews can contain sensitive data, so
do not record requests that return credentials or personal data.
Continue to run the project's automated checks for the work report.

## The base branch

`redpact base` prints `ok`, `repoId`, `base` (the branch work is compared with
and merged into, `""` when there is none), `chosen` (true when a person picked
it, false when Redpact inferred it) and `branches`. `redpact base <branch>`
picks an existing branch for this machine and `redpact base --auto` leaves it
to Redpact again; both print the same. It changes what every worktree of the
repository is compared with and where merges go, so run them only when the
user named the branch or asked for it.

## The base branch app

`redpact app` reaches the repository's app running at the tip of its base
branch, so you can compare what this worktree does with what the base
branch does, or show a reviewer the app before the change. Redpact runs it
in a container from the base branch's own `workspace` image and `app`
settings, with the services its project entry `uses`, and keeps it running
until someone stops it. When the base branch moves, it prepares the new tip
beside the running app and swaps them once the new one answers.

- `redpact app` prints the app as it is now.
- `redpact app start` asks for it; do that when the user wants to see the app
  or agrees, and tell them it keeps running. It returns at once, usually `starting`;
  run `redpact app` again until `state` is `running` or `failed`. A build
  takes as long as the repository's build. A person may have started it
  already; starting it again does no harm and retries a failed commit.
- `redpact app stop` stops it. Stop only an app you started for your task,
  and only when the user does not want to look at it.

It prints `ok` and `app`: `repoId`, `repo`, `branch`, `state` (`starting`,
`running`, `failed` or `stopped`), `commit`, `url`, `startedAt` and `detail`.
`url` is where the app answers while it is `running`; it stays the same
when the base branch moves and when the app or Redpact restarts, and
answers only while Redpact runs. `update` is a newer
base commit being prepared (`starting`) or the last one that failed
(`failed`, with `detail`) while the older app keeps running. When `state`
is `failed`, `detail` says why, such as a missing `app` or `workspace` in the
base branch's settings or the build's last lines, with local values shown as
`***`; tell the user, since fixing it takes a change to the base branch or,
when a variable is missing, a local value only they may set.

## Exit codes

For `redpact test`; the other commands use 0, 2 and 3 the same way.

| Exit | Meaning |
|---|---|
| 0 | every selected test passed |
| 1 | a test failed or a runner failed: read `tests[]` |
| 2 | input or settings problem: read `error.code` |
| 3 | environment problem or internal error |
| 130 | interrupted (Ctrl-C); the run goes on in the runtime |
