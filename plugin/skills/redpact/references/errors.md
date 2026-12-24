# Error codes

An answer that could not do what was asked has `"ok": false` and `error`
with `code` and `message`. The code says what happened; where a code needs
the user, it says so. How to go on is yours to decide.

Exit codes are in [commands.md](commands.md).

## Tests, reports and worktrees

| Code | Meaning |
|---|---|
| `no_worktree` | the folder is not inside a git worktree |
| `git_missing` | git is not installed or cannot run; the user installs it (`redpact doctor` lists what is missing) |
| `not_setup` | `.redpact/settings.json` is missing; set Redpact up only if the user asks |
| `settings_invalid` | the settings file cannot be used, as `message` says; change it only when setting Redpact up is your task |
| `no_tests_matched` | a name you passed is not in `tests` |
| `not_tested` | the worktree has no run yet |
| `uncommitted` | the worktree has changes that are not committed; committing the tested changes as they are keeps the verdict |
| `invalid_request` | the summary is empty, cannot be read, or is not in the format `report.format` asks for (the answer repeats `reportSettings`) |
| `not_supported` | this Redpact version cannot do what was asked; do not work around it |
| `docker_unavailable` | Docker is not running or not reachable; the user starts it |
| `busy` | a test run of the worktree is queued or running |
| `partial` | some of the worktree's containers and volumes were not removed; `failed` lists them |
| `runtime_mismatch` | a runtime of another version is running and could not be replaced, or the running one could not be reached from here; tell the user, who decides whether to stop it |
| `interrupted` | the command stopped waiting for the runtime; a test run goes on there, and `link`, when present, opens it |
| `internal` | Redpact itself failed; read the log `message` names, if any, and tell the user. When the runtime did not start, tell the user: they can start it with `redpact open`, and then you try again. If it keeps failing, see Reporting a bug, below |

## Setup, projects and diagrams

A code not listed here means what the table above says.

| Code | Meaning |
|---|---|
| `no_worktree` | a folder is not inside a git repository |
| `proposal_unreadable` | the proposal file cannot be read |
| `settings_invalid` | the proposed settings cannot be used, as `message` says |
| `list_invalid` | the proposed project list cannot be used, as `message` says |
| `not_supported` | the proposal has out-of-process tests, which this version cannot run |
| `not_checked` | the file is not the one the last check passed |
| `check_failed` | the last check of the file failed; keep failing tests only if the user agreed |
| `settings_exist` | the repository already has settings; replace them only if the user asked |
| `list_exists` | this machine already has a project of that name; replace it only if the user asked |
| `stack_exists` | the repository already has `.redpact/stack.json`; replace it only if the user asked |
| `no_list` | the project has no list on this machine |
| `not_member` | the folder is in none of the project's repositories |
| `no_remote` | a repository has no origin remote, which a saved list names it by; the user adds it |
| `page_unreadable` | the diagram file cannot be read |
| `invalid_request` | the diagram page is empty |
| `too_large` | the diagram page is over 1024 KiB |

## The base branch app

A code not listed here means what the first table says.

| Code | Meaning |
|---|---|
| `no_worktree` | the folder is not inside a git repository |
| `not_found` | the runtime does not know the repository yet; run `redpact status` in it once, then ask again |

## Reporting a bug

When Redpact itself keeps failing, or answers against what this skill says,
tell the user they can report it at https://github.com/wo658/redpact/issues
and offer to draft it: the command, what you expected, what happened, and the
version from `redpact context`. Leave out credentials, private repository
names and personal paths. A user who wants to fix it finds how in the
repository's `CONTRIBUTING.md`.
