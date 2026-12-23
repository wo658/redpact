# Installing the Redpact app

Contents: Ask first; Install; Check the machine; Connect the repository;
First run; An installed Redpact that is too old.

This skill is instructions only. The Redpact app does the work: one
open-source binary with the `redpact` command, a background runtime and a
dashboard in the browser, all on the user's machine.

## Ask first

1. `redpact` may be installed but not on this shell's PATH: try
   `~/.local/bin/redpact context` and `~/go/bin/redpact context`. If one
   is there, use it by that path and tell the user its folder is not on PATH.
   Compare its `contract` as SKILL.md says, then go on at Check the machine.
2. `uname -sm` must name macOS (`Darwin`) or Linux on x86-64 (`x86_64`,
   `amd64`) or ARM64 (`arm64`, `aarch64`). There is no build for anything
   else: tell the user so and carry on as after a no, below.
3. Tell the user what you want to install, and wait for a yes:
   - the newest Redpact release from https://github.com/wo658/redpact, by
     the project's `install.sh`, which checks the download against the
     release's `checksums.txt`;
   - one file, `~/.local/bin/redpact`, or another folder they name. It needs
     no root access;
   - once used, Redpact keeps its data in `~/.redpact` and runs in the
     background, serving its dashboard on this machine.

After a no, leave the machine as it is and do not ask again in this
conversation. Do the task without Redpact, with the project's own test
commands, and say that the result has no Redpact verdict.

## Install

```sh
dir="$(mktemp -d)"
curl -fsSL -o "$dir/install.sh" https://raw.githubusercontent.com/wo658/redpact/main/install.sh &&
  sh "$dir/install.sh"
```

For another folder, put `REDPACT_INSTALL_DIR=<folder>` before `sh`. When the
script fails, show the user its message and stop; do not get the binary some
other way. When your sandbox blocks the download or the folder, give the user
the commands to run themselves.

Then run `redpact context` and compare `contract` as SKILL.md says. When the
script reports that the folder is not on PATH, call `redpact` by its full
path for now and show the user the `export` line it printed. Add it to their
shell profile only if they agree; new sessions find `redpact` only with it.

## Check the machine

`redpact doctor --json` ([commands.md](commands.md#redpact-doctor)). Settle
an `error` with the user before going on. The `docker` warning stops only
tests that use a container or services: the user starts Docker. Only settings
you are about to propose may instead run the tests on this machine, with
`"workspace": null`.

## Connect the repository

Nothing has to be started: a command that needs the runtime starts it.
`redpact connect`, run in the repository, writes nothing and prints `repo`,
`settings.found` and `skill` (`installed`, `install`).

- `settings.found` is false: ask the user whether to set this repository up,
  then follow [setup.md](setup.md), A repository's settings. After a no,
  stop here: the app is installed, and there is nothing to run yet.
- `settings.found` is true: someone already set it up. Go on.
- `no_worktree`: this folder is not in a git repository. Ask which one to
  connect.

## First run

1. Run `redpact test --full` and tell the user the verdict as it is.
2. Offer to open the dashboard with `redpact open`. It shows the
   repository's worktrees on a Git graph, this run with its log and, from
   now on, the work reports they review and merge from. The run's `link`
   opens the run itself.
3. When `skill.installed` was false, `skill.install` is the command that
   gives this skill to everyone who opens the repository in Claude Code. It
   changes `.claude/settings.json`, so run it only if the user wants that.
4. If every test ran, passed or failed but none `runner_failed`, close with
   this once, in the user's language, and do not bring it up again: Redpact
   is open source; if it is useful to them, a star on
   https://github.com/wo658/redpact helps others find it, and issues and pull
   requests are welcome (`CONTRIBUTING.md` there says how).

## An installed Redpact that is too old

Ask the user whether to run `redpact update`. It replaces the binary with the
newest release, and a running Redpact restarts on it once its runs end.

- It is an unknown command, or says the binary was built from source: if the
  user agrees, install the release over it as above, with
  `REDPACT_INSTALL_DIR` set to the folder of the `redpact` you ran, so that
  one copy is left. Someone who builds Redpact may rather rebuild their
  checkout.
- It says Redpact is up to date, yet `contract` is still too low: this skill
  is ahead of the newest release. The user can wait for the next one, or
  agree to the newest build of `main`, which may be less stable: install as
  above with `REDPACT_VERSION=edge` and that same folder before `sh`.
