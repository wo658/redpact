# Redpact plugin

[Redpact](https://github.com/wo658/redpact) runs a repository's own tests for
coding-agent worktrees, compares failures with the base branch and gives you
a work report to merge from. This plugin gives Claude Code and Codex the
`redpact` skill, which tells the agent how to work with it.

## Install

In Claude Code:

```text
/plugin install redpact --marketplace wo658/redpact
```

For Codex, in a shell:

```sh
codex plugin marketplace add wo658/redpact && codex plugin add redpact@redpact
```

## Examples

Ask your agent in your own words, for example:

- **"Set Redpact up for this repository."** The agent finds the test commands
  the project already has, lets Redpact run them once and shows you the
  settings. It writes them after you agree.
- **"Fix the login redirect loop in a new worktree and send me a report."**
  The agent works on a branch of its own, runs the tests through Redpact and
  submits a work report. You read it in the dashboard, then merge the branch
  or ask for changes there.
- **"Is this branch ready to merge?"** The agent runs every default test and
  tells you the verdict, with the failures the base branch already has kept
  apart from the new ones.

## Requirements

- The Redpact app, a free download that runs on your machine. When it is
  missing, the agent offers to install the newest release with the project's
  [install script](https://github.com/wo658/redpact#install), which checks
  the download and puts one file in `~/.local/bin`. It does so only after you
  agree; you can also install it yourself first.
- macOS or Linux, on x86-64 or ARM64. Docker for tests that use containers.

## What it runs

- The install script, if you agreed to it.
- After that, the `redpact` CLI in the current worktree. Redpact runs the test
  commands your repository declares in `.redpact/settings.json`.
- No API keys are needed. When a merge conflicts or breaks tests, or you ask an
  agent something in the dashboard, Redpact starts the `claude` CLI you are
  already signed in to.

## Your data

**Redpact collects no personal data. Everything it stores stays on your
computer.** It has no account, no server of its own and no telemetry, so it
sends its developer nothing.

Runs, logs, reports and settings are kept in `~/.redpact` until you delete them
there. The only personal data Redpact itself adds to them is the names of commit
authors, read from your repository's Git history to show who made a change.

It uses the network for these:

- **GitHub releases:** the install and each update download from there. A
  running Redpact also asks once a day for the newest version number, and
  sends nothing about you or your code with it.
- **Your Git remote:** when you ask for a pull request, Redpact fetches from the
  remote, pushes the branch and opens the pull request with the `gh` CLI.
- **Container registries:** Docker pulls the images your project names.
- **Your coding agent:** what the agent reads, such as code and test logs,
  goes to its provider under your own account, as it does without Redpact.

The commands your repository declares can reach whatever they reach when you
run them yourself.

Values you keep with `redpact env set`, such as a database password, stay in
that folder. Test logs show `***` in their place when they have four
characters or more.

## Help

Ask a question or report a bug in
[GitHub issues](https://github.com/wo658/redpact/issues). For a security
problem, see [SECURITY.md](https://github.com/wo658/redpact/blob/main/SECURITY.md).

## License

Apache-2.0
