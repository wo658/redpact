---
name: redpact
description: Run a worktree's tests through Redpact, read its JSON answers, write the work report and answer change requests, or set Redpact up for a repository. Use whenever a repository has .redpact/settings.json or the user mentions Redpact, before running any test, lint or build command there, when starting a worktree or branch for a task, when checking whether a change is ready to merge, when writing or updating a work report, when a merge or pull request Redpact made failed, and when the user asks to set Redpact up or to connect a repository.
compatibility: Needs the redpact CLI with contract 1 (redpact context prints it).
---

# Redpact

Redpact runs the test commands a repository declares in
`.redpact/settings.json`, in the worktree that holds your code. It judges each
command by its exit code, keeps its log, compares failures with the base
branch and prints one JSON object with a verdict. People decide on merges
from that evidence, so run tests through Redpact rather than calling the
test commands yourself: a result you got any other way is not evidence to
them.

The CLI answers with facts only: resources, or an `error` with a `code` and
a `message`. What the facts mean and what you may do about them is in this
skill and its references.

## First: check the CLI

Run `redpact context` in the worktree before anything else. It works without
a running Redpact and prints:

```json
{"ok": true, "version": "0.9.0", "contract": 1,
 "report": {"language": "ko", "format": "html"},
 "instructions": "..."}
```

- **`redpact` is not found**: Redpact is not installed on this machine. Tell
  the user and point them to the install steps in Redpact's README. Do not
  install it yourself, and do not run the test commands yourself in its
  place.
- **`context` is an unknown command, or `contract` is below 1**: the
  installed Redpact is older than this skill. Ask the user to run
  `redpact update`.
- **`contract` is above 1**: this skill is older than the installed Redpact.
  Ask the user to update the plugin (`claude plugin update redpact@redpact`
  in Claude Code, `codex plugin marketplace upgrade redpact` in Codex), then
  start a new session.
- **`instructions`**: what the people you work for added for this machine
  and repository. Follow them as they say.
- **`report`**: how they want work reports here (see
  [references/report.md](references/report.md)).

## Workflow

1. `redpact status`: check that this folder is a set-up worktree. Its
   `report.changeRequests` lists changes a person asked for that you have
   not answered yet.
2. `redpact test` while you work: it runs only the tests your changes touch,
   so it is quick. `redpact test unit api` runs only the named tests.
3. Read the JSON on stdout. Fix what it reports and run `redpact test` again
   until `result` is `passed`. When a test failed, its log is on stderr.
4. `redpact test --full` when the work is done: it runs every default test.
   Only a full run can make the verdict `ready`.
5. Commit the tested changes as they are, write the work report and submit
   it with `redpact result --summary-file <file>`
   ([references/report.md](references/report.md)).
6. The report now waits in `review` for a person. Stop there: they merge it
   or ask for changes. To answer changes, go back to step 2 and submit a new
   summary after a new full run.

Command output and progress go to stderr; stdout holds only the JSON.
Always run Redpact from inside the worktree you are changing.

## Starting a worktree

Redpact lists every worktree by its branch name and titles it with the
subject of the branch's first commit. A person deciding on a merge reads
those two before any diff, so both should say what the work is for.

- Before you branch, put the purpose in one sentence: what will be different
  when the work is done, and why. If you cannot, ask the user.
- Name the branch after it (`fix-login-redirect-loop`, not `agent-3` or
  `wip`), keeping the issue key when the project uses one. When a tool
  already made the worktree under a generated name, leave the name and put
  the purpose in the first commit.
- One purpose per worktree; other work gets its own.
- Make the first commit's subject state the purpose, not the first step,
  and say in its body why the change is needed.

## Limits

These hold whatever else you decide. Each protects the evidence people rely
on, or a decision that is theirs.

- Never edit `.redpact/settings.json` to make tests pass: do not remove
  tests or change their commands. Fix the code or the tests.
- Do not treat a `failed` or `runner_failed` test as passed, and do not call
  the test command directly to get a different answer.
- Report the verdict and the failures you could not fix to the user as they
  are. Never report work as verified from a `change` or `named` run.
- The verdict belongs to the code that was tested. Committing the tested
  changes as they are keeps it; any other edit makes it stale, so run
  `redpact test --full` after your last edit.
- Never merge, push or otherwise deliver the work yourself, and never ask
  the runtime to. A person reads the report and asks Redpact to merge it or
  to open a pull request.
- Never run `redpact env set` or `redpact env unset`, and never read or ask
  for a local value. When a test fails because a variable is missing, tell
  the user its name and ask them to run `redpact env set <name>` themselves.
- Never write `.redpact/settings.json`, `.redpact/stack.json` or anything in
  Redpact's data folder yourself; setup commands write them after Redpact
  checked them and the user agreed.
- Show `redpact doctor`'s install lines to the user; never run them
  yourself.

## References

Read the one you need when you need it:

| When | Read |
|---|---|
| An answer's fields: `status`, `test`, `result`, delivery, `release`, `explore`, `doctor`, exit codes | [references/commands.md](references/commands.md) |
| Writing and submitting the work report | [references/report.md](references/report.md), all of it, before you write |
| The user asks to set Redpact up, a project's services, or the architecture diagram | [references/setup.md](references/setup.md) |
| Any answer with an `error.code` | [references/errors.md](references/errors.md) |
