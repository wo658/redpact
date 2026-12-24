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

Then ask your agent to set Redpact up for the repository you are in.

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
- Everything runs on your machine. No API keys are needed. To merge, Redpact
  starts the `claude` or `codex` CLI you are already signed in to.

## License

Apache-2.0
