---
name: redpact
description: Run a worktree's tests through Redpact and act on its JSON verdict, or set Redpact up for a repository. Use when starting a worktree or branch for a task, before running any test command, when checking whether a change is ready to merge, when the user asks to set Redpact up, or when the user mentions Redpact.
---

# Redpact

Redpact runs the test commands a repository declares in
`.redpact/settings.json`, in the worktree that holds your code, judges each by
its exit code, keeps its log and prints one JSON object with a verdict.
People decide on merges from that evidence, so run tests through Redpact
rather than calling test commands yourself.

This guide comes from the installed `redpact` binary. Run `redpact guide` to
read the version that matches it; it wins over any other copy. The people you
work for may add their own instructions at its end; follow them as it says
there.

## Workflow

1. `redpact status` — check that this folder is a set-up worktree and read
   `next`.
2. `redpact test` — while you work: runs only the tests your changes touch,
   so it is quick. `redpact test unit api` runs only the named tests.
3. Read the JSON on stdout. Fix what it reports and run `redpact test` again
   until `result` is `passed`.
4. `redpact test --full` — when the work is done: runs every default test.
   Only a full run can make the verdict `ready`.
5. `redpact result --summary-file <file>` — once the full run passes, report
   your work for a person to review (see Work report).
6. Leave a workspace session available for the reviewer. See Releasing a
   worktree for early cleanup and for `keep: "run"`.

Command output and progress go to stderr; stdout holds only the JSON. Always
run from inside the worktree you are changing.

## Exploratory HTTP checks

When you want a reviewable record of requests to a running application,
run `redpact explore start "<question>"` in its worktree. Use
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
stay out of the record. Body previews can contain sensitive data.
Continue to run the project's automated checks for the work report.

## Starting a worktree

Redpact lists every worktree by its branch name and titles it with the
subject of the branch's first commit. A person deciding on a merge reads
those two before any diff, so both must say what the work is for.

1. Before you branch, write the purpose in one sentence: what will be
   different when the work is done, and why. If you cannot, ask the user
   instead of guessing.
2. Name the branch after that purpose: `fix-login-redirect-loop`, not
   `agent-3`, `wip` or a date. Keep the issue key when the project uses one.
3. Keep one purpose per worktree. Work that serves another purpose gets its
   own worktree and branch.
4. Make the subject of the first commit state the purpose, not the first
   step: "Stop the login redirect loop for expired sessions", not "Update
   auth.go". Say in its body why the change is needed and how to tell it is
   done.
5. Run `redpact status` in the new worktree before you change anything.

When a tool made the worktree for you under a generated branch name, leave
the name as it is and put the purpose in the first commit.

## `redpact status`

```json
{"ok": true, "worktree": "/path/to/worktree",
 "settings": {"found": true, "valid": true, "tests": ["unit"], "warnings": []},
 "next": "Run `redpact test` to run the tests your changes touch."}
```

`settings.found` is false when `.redpact/settings.json` is missing;
`settings.valid` is false when it cannot be used. When `ok` is false, `error`
says why. Status never runs tests. For a workspace session, `services` lists running
services by name and maps each container TCP port to its host address.

Once the worktree has a work report, status adds `report`: `state`,
`version` and `changeRequests`, the changes asked for that you have not
answered yet, and `delivery` while the work is being merged or after that
ended. `next` speaks of the delivery first, then of the change
requests.

## `redpact doctor`

Checks git, the programs the declared tests call, Docker and the agent CLIs,
and prints how to install what is missing. `--json` prints `ok` and
`checks[]` (`name`, `level` of `ok`, `error` or `warning`, `detail`,
`install`). Run it when a test cannot start because a program is missing.
Show its `install` lines to the user; never run them yourself.

## `redpact test` output

- `ok`: false when the request could not run at all; then only `error`
  (`code`, `message`) and `next` are present.
- `result`: `passed` when every selected test passed, otherwise `failed`.
- `scope`: `change` (the tests your changes touch), `full` (every default
  test) or `named`. A change run that cannot tell what is touched runs as
  `full` and says why in `escalated`. `skipped[]` lists the tests it left out.
- `verdict.state`: `ready`, `blocked`, `stale` or `unverified`.
  `verdict.reasons` explains anything but `ready`: `new_failures` (a test
  fails here and passes on the base branch), `conflict` (the branch does not
  merge into the base branch cleanly; `conflicts` lists the paths: merge the
  base branch into yours, resolve them, commit and run again), `not_run` (a
  test did not run to its end), `not_compared` (a failure could not be
  compared with the base branch), `flaky` (a test failed that has also passed
  on this same code) or `source_changed` (the code changed while the tests
  ran: run again without editing meanwhile) or `partial` (not a full run).
- `tests[]`: one entry per test with `name`, `command`, `result`, `exitCode`
  and `durationMs`.
- `tests[].state`: what the result means next to the base branch. Redpact
  runs each failed command on the base branch too (its log is on stderr as
  `<name>@base`) and remembers earlier results on the same code:
  - `healthy`: passed.
  - `new_failure`: fails here, passes on the base. This worktree broke it;
    fix it.
  - `broken_on_base`: fails on the base too. This worktree did not break it
    and it does not count against the verdict. Tell the user; fix it only if
    that is your task.
  - `flaky`: both passed and failed on this same code. Run again; if it keeps
    changing, tell the user.
  - `not_compared`: failed, and the base has no result, for example because
    the base worktree lacks installed dependencies. Treat it as yours.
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
  says nothing about the code. For a missing program, ask the user to run
  `redpact doctor`; a fresh worktree may also lack installed dependencies
  such as `node_modules`.
- `warnings`: settings that work but should be written differently.
- `next`: the next action. Follow it. It is left out when every test passed
  and nothing is left to do.
- `id`, `checkoutId`, `status`, `startedAt`, `finishedAt`: the run and the
  worktree it belongs to. `source` is the commit and a hash of uncommitted
  changes at the start and end of the run. `link` opens the run in the web
  UI. None of them needs action.

## Work report

Every worktree has one work report. It joins your summary with what Redpact
knows (commits, changed files, the verdict), and a person reads it and
either merges the work or asks for changes. Merging is the person's
decision.

1. After `redpact test --full` passes, commit the tested changes as they
   are. A report covers committed work only: `redpact result` refuses a
   worktree with changes that are not committed (`uncommitted`).
   Committing the tested code as it is keeps the verdict, so no new run is
   needed.
2. Write the report to a file and run `redpact result --summary-file <file>`.
   `--summary "<text>"` passes short text inline.
3. Follow `next`. In `review` the report waits for a person: stop and wait.
4. When a person asks for changes, `redpact status` and `redpact result`
   list them and quote them first in `next`. Make the changes, run
   `redpact test --full`, commit, then submit a new summary, which answers
   the requests.

### Writing the report

A person reads the report to decide whether the work goes in, often without
reading the diff. The Diff tab already shows the diff, and Redpact shows
the verdict, the commits and the changed files beside the page, so do not
repeat them. Make the page the way Claude makes an artifact, for that person,
not for another agent: it helps them understand the work quickly. It fills
the report pane, runs its own scripts and can be opened full screen.

Start from what the reader must understand, not from a list of headings:

1. **What was asked and what is now true**, in a sentence or two at the top.
2. **How it works now**, with the one picture that makes it click: the
   flow, the screen, the states, the numbers, drawn in HTML, CSS or inline
   SVG.
3. **What you decided and what you left out**, each choice with its
   alternative, in a few lines or a table.
4. **What to check by hand**, as a short list with checkboxes.
5. **What is left**: risks, and anything you could not verify. Mark it so
   it stands out.

Leave code diffs out of the page: the reader reads them in the Diff tab,
and code in the page makes it harder to read. Name a file with a link that
opens it there (below) when the text needs it. Keep prose short. Run `redpact guide report`
before you make the page: it says how to plan it, pick its picture, draw
diagrams, follow the reader's theme and keep it from breaking. No style is
imposed; a project may describe its own in a file that `report.style`
names.

The `report` settings say in which language and format to write, and for
an HTML page which style file to follow, if any; the end of
`redpact guide` and every `next` that asks for a summary repeat them.
`redpact result` refuses a summary in another format with `invalid_request`.

- **html** (the default): one self-contained HTML page in a `.html` file,
  with its own `<style>` and `<script>`. It runs in a frame of its own and
  loads what a Claude artifact may: scripts from cdnjs.cloudflare.com,
  cdn.jsdelivr.net/npm/, unpkg.com, cdn.tailwindcss.com, code.jquery.com
  and cdn.plot.ly (pin an exact version), and fonts through a Google Fonts
  `<link rel="stylesheet">`. Nothing else loads: images and media only as
  `data:` or `blob:` URLs, and `fetch` reaches nowhere. Prefer inline SVG,
  HTML and CSS where they do, so the page still reads offline. Forms do not
  submit and windows do not open; use buttons and inputs with scripts
  instead.
- **markdown**: one Markdown file in a `.md` file, with headings, lists,
  tables and code blocks. It is shown as a quiet, readable page.
- **any**: either, as suits the report.

What Redpact gives the page:

- `window.redpact` holds the report's data when your scripts start:
  `version`, `state`, `facts` (the branch, commits, file counts and verdict
  as `redpact result` prints them) and `changes` (each changed file's
  `path`, `status`, `additions`, `deletions` and `hunks`; null when they
  could not be read). `redpact.openFile(path)` opens a changed file in the
  Diff tab.
- A link with `data-file="path"` or `href="redpact:changes/path"` opens a
  changed file in the Diff tab; an `https:` link opens in a new tab
  when the reader clicks it.
- CSS variables holding the app's own colours and fonts, in the theme the
  reader has chosen, which the page follows as they switch; `--rp-bg` is
  the app's surface, so a page on it reads as part of the app: `--rp-bg`, `--rp-fg`, `--rp-muted`, `--rp-line`,
  `--rp-soft`, `--rp-accent`, `--rp-add`, `--rp-add-bg`, `--rp-del`,
  `--rp-del-bg`, `--rp-warn`, `--rp-warn-bg`, `--rp-sans` and `--rp-mono`.
  The page starts with only a light reset: no body margin, fonts,
  colours. It fills the pane's width with no gutter; your styles decide
  the rest.

The format is told from the file's extension, or, for other names and for
`--summary`, from the text: text that starts with `<` is HTML.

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
run is the evidence. Redpact merges nothing for a pull request: it pushes
only a branch that already holds `origin/<target>`. When the work may go
out as a pull request, fetch origin and merge `origin/<target>` into your
branch, resolve any conflicts and commit before `redpact test --full`, so
the code people review on GitHub is the code your run tested. Never
merge, push or otherwise deliver the work yourself, and never ask the
runtime to. What `delivery` asks of you is in `next`:

- `merging`: leave the worktree as it is until the merge ends.
- `merged`: the work is on `delivery.into`. Nothing more to do.
- `pr_open`: a pull request is open at `delivery.url`; people review and
  merge it on GitHub. Nothing more to do unless they ask for changes. Never
  push the branch yourself.
- `merge_failed`: nothing was merged; `delivery.reason` and `delivery.detail`
  say why. After a `conflict` Redpact opens a change request (`"by":
  "redpact"`) naming the paths: merge the target branch into your branch,
  resolve the conflicts, commit, run `redpact test --full` and submit a new summary,
  which a person reviews again. After `tests_failed` the change request
  names the tests the merge broke: merge the target branch in, fix them and
  do the same. `agent_failed` and `agent_overreach` ask the same of you. After `target_moved`,
  `target_dirty` or `canceled` your code is fine: tell the user, who can ask
  Redpact to merge it again, and leave the code as it is. After `stale` the
  code, the summary or the change requests moved on while the merge waited;
  `next` says what is open. After `base_not_merged` no pull request was
  opened: your branch lacks `origin/<target>` as it is now. The change
  request says what to do: fetch origin, merge `origin/<target>` in,
  resolve the conflicts, commit, run `redpact test --full` and submit a new
  summary.

- A merge is bound to the commit the worktree held when the person asked for
  it. A commit after that ends the merge with `stale`, so leave the code as
  it is while it is being merged. Changes that are not committed do not change
  the report and are never merged.
- Never merge your own work, and never write to the data folder or call the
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

## Exit codes

For `redpact test`; the other commands use 0, 2 and 3 the same way.

| Exit | Meaning |
|---|---|
| 0 | every selected test passed |
| 1 | a test failed or a runner failed: read `tests[]` |
| 2 | input or settings problem: read `error.code` |
| 3 | environment problem or internal error |
| 130 | interrupted (Ctrl-C); the run goes on in the runtime: read `next` |

## Error codes

| Code | Meaning | What to do |
|---|---|---|
| `no_worktree` | the folder is not inside a git worktree | `cd` into the worktree and run again |
| `git_missing` | git is not installed or cannot run | ask the user to run `redpact doctor` and install what it lists; do not install it yourself |
| `not_setup` | `.redpact/settings.json` is missing | tell the user; set Redpact up only if they ask (`redpact guide setup`) |
| `settings_invalid` | the settings file cannot be used; `message` says where | report it to the user, or fix it only if setting Redpact up is your task |
| `no_tests_matched` | a name you passed is not in `tests` | use a name from `redpact status`, or pass no names |
| `not_tested` | `redpact result` in a worktree with no run yet | run `redpact test` first |
| `uncommitted` | `redpact result` in a worktree with changes that are not committed | commit the tested changes as they are and submit again |
| `invalid_request` | `redpact result` got an empty summary, a file it cannot read, or a format the settings do not ask for | write the report as `next` says and submit it again |
| `not_supported` | this Redpact version cannot do what was asked | tell the user; do not work around it |
| `docker_unavailable` | Docker is not running or not reachable | ask the user to start Docker |
| `busy` | `redpact release` while a test run of the worktree is queued or running | wait for the run to end, then release again |
| `partial` | `redpact release` removed some of the worktree's containers and volumes, not all; `failed` lists the rest | run `redpact release` again; if it keeps failing, tell the user |
| `runtime_mismatch` | the background runtime could not be replaced with this version | ask the user to stop the old runtime |
| `interrupted` | `redpact test` was stopped while waiting; the run was not canceled | follow `next`: the result appears at `link` |
| `internal` | a Redpact bug | report `message` to the user |

## Setting Redpact up

Do this only when the user asks you to set Redpact up: the settings of a
repository, or a project of several repositories that share services. Run
`redpact guide setup` and follow it. Never write `.redpact/settings.json` or
`.redpact/stack.json` yourself; the setup guide's commands write them after
Redpact checked them and the user agreed.

When the user asks you to draw the project's architecture, follow "Drawing
the architecture" in `redpact guide setup`: you write one self-contained
HTML page and hand it in with `redpact project diagram <file.html>`.

## Rules

- Never edit `.redpact/settings.json` to make tests pass: do not remove tests
  or change their commands. Fix the code or the tests.
- Do not treat a `failed` or `runner_failed` test as passed, and do not call
  the test command directly to get a different answer.
- Report the verdict and the failures you could not fix to the user as they
  are. Never report work as verified from a `change` or `named` run.
- The verdict belongs to the code that was tested. Committing the tested
  changes as they are keeps it; any other edit makes it stale, so run
  `redpact test --full` again after your last edit.
- Never merge your own work. A person reads the report and merges it or asks
  for changes; you answer with code and a new summary.
- Never run `redpact env set` or `redpact env unset`, and never read or ask
  for a value. When a test fails because an environment variable is missing,
  tell the user its name and ask them to run `redpact env set <name>` in the
  repository themselves. `redpact env list` shows which names are set.

## Settings

`.redpact/settings.json` lives at the repository root and is committed.
It is written through `redpact setup apply` (`redpact guide setup`).
Unknown keys are rejected. `redpact schema settings` prints the file's JSON
Schema, every key with its type and default, for this version.

```json
{
  "tests": {
    "unit": {"mode": "in-process", "command": "go test ./..."},
    "lint": {"mode": "in-process", "command": "golangci-lint run ./..."}
  },
  "default": ["unit", "lint"]
}
```

- `tests.<name>`: a check to run. The name is a label. Tests, linters,
  formatters and builds all fit: anything that exits 0 when it passes.
- `mode`: `in-process` (the tests call the code directly) or `out-of-process`
  (Redpact starts the app and the tests reach it from outside).
- `dir`: optional folder the command runs in, relative to the worktree root.
  Useful when one repository holds several projects.
- `command`: shell command run in `dir` (the worktree root by default). Exit
  code 0 means passed and anything else means failed, so write commands that
  exit non-zero on failure: `gofmt -d .` rather than `gofmt -l .`, no
  `|| true`, and no pipe such as `| tee`, which reports only its last command.
- `timeout`: optional, such as `"10m"`; 30 minutes by default.
- `paths`: optional globs of the files the test checks, relative to the
  worktree root (`"web/**"`, `"**/*.go"`). `redpact test` skips the test when
  no changed file matches. Without it the test always runs. A changed file
  that matches no test's `paths` runs every test.
- `changeCommand`: optional command `redpact test` runs instead of `command`
  so the project's tool runs only the cases the changes touch, for example
  `npx vitest run --changed $REDPACT_BASE`. It must exit 0 when no case is
  selected. `redpact test --full` always runs `command`.
- `env.passthrough`, `env.set`: optional variables beyond the built-in allow
  list.
- Local values: the user keeps per-machine values such as database URLs and
  API keys with `redpact env set <name>`. Every test of the repository gets
  them, `env.set` wins over them, and their values show as `***` in logs.
  They are not part of the settings file.
- `uses`: optional services the test needs from the project's service list,
  such as `["mysql", "api", "llm=mock"]` (`redpact guide setup` explains
  projects). `redpact test` starts them before the command, passes their
  addresses as variables, and retains container services for workspace sessions.
- `results`: optional, where the command writes per-case results, so
  failures are named and compared case by case: `{"format": "junit", "path":
  "build/test-results/test/*.xml"}`, `{"format": "go-json"}` for `go test
  -json` output or `{"format": "vitest-json"}` for Vitest's json reporter.
  `path` is a glob relative to `dir`; without it the JSON formats read the
  command's output. Results never change whether a test passed.
- `default`: the tests a run without names covers. Without it, every
  in-process test is a default test.
- `workspace`: new repository setup chooses and saves a container image if
  omitted. Explicit `null` selects host execution. A workspace object runs
  every test in a container instead of on this
  machine: `{"image": "eclipse-temurin:21-jdk", "cache": ["/root/.gradle"]}`.
  By default (`keep: "session"`) the workspace and its container services
  stay up for review. They stop after `idle` (default `30m`) and restart on
  use. `keep: "run"` uses disposable containers. Worktree files sync by diff
  into a volume at `/workspace` that keeps build output between runs, and
  `redpact test --full` recreates the workspace and its container services. `cache` paths are kept in
  volumes the repository's worktrees share. `include` lists files Git
  ignores that the tests still need; `docker: true` lets the tests start
  containers themselves. Commands get only the variables the test lists and
  the local values, never this machine's `PATH`; failures to start or sync
  the container fail the test as `runner_failed`. `redpact guide setup`
  explains when to use it.

Every command gets `REDPACT_SCOPE` (`change`, `full` or `named`),
`REDPACT_BASE` (the commit where the branch left the base branch, or empty)
and `REDPACT_CHANGED_FILES` (a file listing the changed paths, one per line).

Newer Redpact versions accept more keys. `redpact guide` from the installed
binary describes exactly what it supports.
