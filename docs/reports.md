---
title: Work reports and merging
description: How agents submit a work report, how you review it on the Git graph, and how Redpact merges the branch.
---

Every worktree has one work report. It joins the agent's summary of the work
with what Redpact knows: the commits, the changed files and the verdict of
the last run. You read it and either ask for changes or ask Redpact to merge
the work. Asking Redpact to merge is the decision: there is no separate
approval step.

## The agent submits a report

After `redpact test --full` passes, the agent commits the tested changes and
submits its summary:

```sh
redpact result --summary-file report.html
redpact result --summary "Stop the login redirect loop for expired sessions."
```

- A report covers committed work only: `redpact result` refuses a worktree
  with uncommitted changes.
- The summary is an HTML page by default, or Markdown, as the repository's
  `report.format` setting asks (see [Settings](./settings.md#reports-and-delivery)).
  The redpact skill tells the agent how to make the page.
- A summary does not change the verdict.
- `redpact result` with no flag prints the report as JSON: its `state`,
  `version`, `facts`, open `changeRequests` and `delivery`. The shape is the
  `ResultOutput` type in [`internal/api/result.go`](../internal/api/result.go).

A report moves through these states: `draft` (no summary yet), `review`
(waiting for you), `merging`, `merged`, `merge_failed` and `pr_open`.

## Review it on the Git graph

Run `redpact open`. The dashboard shows every worktree as a branch on the
Git graph, titled by its branch name and the subject of its first commit.
Select one to see:

- **Report:** the agent's page, shown in a sandboxed frame. It follows the
  dashboard's light or dark theme, and its links can open a changed file.
- **Diff:** the changes, file by file, with the lines added and removed on
  the tab. A changed image shows its old and new versions side by side; you
  can also swipe between them or fade one into the other.
- **Tests:** the runs, their logs and the comparison with the base branch.

Drag the edge of the sidebar, the Agent chat, a file list, the details beside a
report or a test log to resize it. Double-click the edge to go back to the
default size. This browser remembers the sizes.

### Keyboard shortcuts

| Mac | Windows and Linux | What it does |
| --- | --- | --- |
| `J` / `K` | `J` / `K` | Open the next or previous worktree in the sidebar |
| `⌥1` / `⌥2` / `⌥3` | `Alt+1` / `Alt+2` / `Alt+3` | Open Overview, Diff or Tests |
| `⌘⏎` | `Ctrl+Enter` | Move to **Merge**; press `Enter` to ask for the merge |
| `⌘K` | `Ctrl+K` | Search pages and worktrees |
| `⌘B` | `Ctrl+B` | Show or hide the sidebar |
| `?` | `?` | List the shortcuts |

`J` and `K` follow the order of the sidebar and skip folded groups. Hold `⌥`
or `Alt` to see the number of each tab. The keyboard button beside
**Worktrees** opens the same list as `?`. Turn off **Single-key shortcuts**
there if `J`, `K` and `?` get in your way; this browser remembers it.

The shortcuts are off while you type, while a dialog or menu is open and
while the focus is inside an HTML report: click outside the report to use
them again. `⌘K` and `⌘B` also work while you type.

### Ask questions and request changes

Open **Agent** beside **Merge**. The signed-in Claude Code CLI reads the
worktree and answers questions. When you explicitly ask for a change,
Redpact records your message in **Activity** on the current review. A
recorded request blocks merging until the work is resubmitted. Check
Activity for the receipt.

While the agent works, the chat lists each file it reads, search and command,
and says when it is thinking. The answer replaces the list, which stays one
click away under **Worked for … seconds**. The latest conversation about the
report comes back when you reload the page. The pencil button at the top
starts a new chat, and so does each new report version.

The chat agent cannot edit files. The original agent sees the request in
`redpact status`, makes the change, runs `redpact test --full` and submits
a new summary. If its session has ended, Redpact does not restart it.

## Request the merge

When the report is ready, press **Merge** at the end of the tab row. It is
the header's only decision. Blocked work shows the same button, outlined:
merging it is still your call. Its menu offers the two ways to deliver the
work:

- **Merge into `<base>` here:** Redpact merges the branch locally, in a
  worktree of its own, and moves the base branch. If the base branch moved
  since the branch left it, Redpact first runs the default tests on the
  merged code and refuses the merge if it broke a test that passes on the
  base branch.
- **Open a pull request into `origin/<base>`:** Redpact pushes the branch
  with your Git credentials and opens a pull request with your signed-in
  `gh` CLI. It asks you once per repository and remote before the first
  push. It pushes only a branch that already holds `origin/<base>`, so the
  code people review on GitHub is the code the run tested. With
  `delivery.conflicts` set to `review`, Redpact merges `origin/<base>` in and
  tests it for you.

Which way the button offers first comes from the `delivery.how` setting.

A local merge that conflicts is handed to Redpact's merge agent, which
resolves the conflicts in Redpact's merge worktree. If it cannot, or changes
files that did not conflict, nothing is merged.

A branch without a report, such as one made without Redpact, can be merged or
opened as a pull request too, once it has commits of its own. For a local
merge Redpact always runs the default tests on the merged code, even when the
base branch did not move. If one that passes on the base branch fails, nothing
is merged and the merge agent does not try to fix it. For a pull request
Redpact pushes the branch without testing it first, unless it has to merge
`origin/<base>` in.

The merge is bound to the commit and the report version you read. If the
agent commits again, or a new summary comes in while the merge waits,
nothing is merged and the report says so.

### Review how conflicts were resolved

By default a resolved merge lands as soon as its tests pass. In a project
where people want to read the resolution first, commit this to
`.redpact/settings.json`:

```json
{ "delivery": { "conflicts": "review" } }
```

When the merge agent then writes code, to resolve conflicts or to fix tests
the merge broke, Redpact tests the result and commits it to the work's own
branch as a merge of the base branch. Nothing lands and nothing is pushed.
The report returns to review, and Overview shows each file from the conflict
to its resolution. Press **Merge** or **Open pull request** again to deliver
it, or ask for changes. A pull request's description names the merge commit
and the files that conflicted.

A merge that needed no new code is not held back: it lands, or the pull
request opens, once its tests pass. Redpact moves the branch only while its
worktree has no uncommitted changes and no newer commit. It reads the
setting from the worktree being delivered, so a branch made before you added
it needs the setting merged in first. Conflicts that appear after a pull
request is open are left to GitHub.

### When a merge fails

Nothing reaches the base branch when a merge fails. The report shows why,
for example a conflict, tests the merge broke, or a base branch that kept
moving. For a conflict or broken tests Redpact opens a change request for
the branch's agent, which merges the base branch in, fixes what broke and
submits a new summary for you to review.

## Who writes to Git

Only Redpact writes to Git on the agents' behalf. The agent that did the
work never merges or pushes it: it commits in its own worktree and submits a
report. The agents Redpact starts, for Ask and for merge conflicts, run
inside the CLI's sandbox and never get a sandbox bypass flag.

After the merge, Redpact cleans up the worktree's workspace session and its
services.
