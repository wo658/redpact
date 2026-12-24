---
title: Connect a repository
description: Install the agent skill in a repository and have your coding agent set Redpact up.
---

Connecting a repository takes two steps: install a skill that tells your
coding agent to use Redpact, then ask the agent to set Redpact up. You never
write the settings by hand: the agent proposes them, Redpact checks them, and
you agree before they are written.

## 1. Install the skill

The skill ships as the `redpact` plugin, in the marketplace this repository
holds. Run the command from a checkout of the repository you want to test:

| Agent | Command | Recorded in |
| --- | --- | --- |
| Claude Code | `claude plugin install redpact --marketplace wo658/redpact --scope project` | `.claude/settings.json` |
| Codex | `codex plugin marketplace add wo658/redpact && codex plugin add redpact@redpact` | `~/.codex/config.toml` |

In a Claude Code session, `/plugin install redpact --marketplace wo658/redpact`
does the same. Use `--scope user` to install it for your user instead of one
repository. Codex installs plugins for your user only; to give one
repository the skill for Codex, run
`npx skills add wo658/redpact --skill redpact -a codex` there, which writes
`.agents/skills/redpact/` and needs Node.js. Without either, copy the
[`plugin/skills/redpact`](https://github.com/wo658/redpact/tree/main/plugin/skills/redpact)
folder to `.claude/skills/redpact/` or `.agents/skills/redpact/` yourself.

The skill is instructions only and works with the Redpact app. Where the app
is not installed, for example on a teammate's computer that has only the
committed skill, the agent says so and uses the project's own test commands
until that person [installs it](./installation.md).

The skill holds every instruction an agent follows with Redpact; the CLI
answers with facts and error codes only. Each answer's shape has a contract
number: the skill names the one it was written for, and `redpact context`
prints the installed binary's. When they differ the agent tells you which to
update, the plugin or Redpact (`redpact update`). Redpact never writes or
replaces the skill in your repository.

`redpact connect`, run in the repository, says whether it has the skill for
Claude Code and settings yet, and prints the command that installs the
skill. The Redpact skill group in the dashboard's Settings › Agents says,
for each coding agent, whether it is installed for you, and gives the
command that installs it where it is not.

## 2. Ask the agent to set Redpact up

Start a new agent session in the repository, so it loads the skill, and ask
it to set Redpact up. The agent follows the skill's setup reference:

1. `redpact setup scan` guesses test commands from the build files.
2. The agent reads the README, build scripts and CI workflows, and writes a
   proposal: the commands the repository really uses, such as unit tests,
   integration tests, linters and type checks.
3. `redpact setup check <file>` runs every proposed test once and reports
   which passed, which failed and which could not run.
4. The agent shows you the proposal and the result, and asks whether to keep
   it. Failing tests are kept only if you say so.
5. After you agree, `redpact setup apply <file>` writes
   `.redpact/settings.json`. It never replaces existing settings unless you
   asked for that.

If the repository's tests need a database, a broker or another repository's
app, the agent can also set up a project: a list of services shared by
several repositories. See [Services](./settings.md#services).

## 3. Commit

Commit what the setup added, so every clone and every agent gets it:

- `.redpact/settings.json`: the tests Redpact runs.
- The repository's skill, if you installed it there: `.claude/settings.json`
  for the Claude Code plugin, or `.agents/skills/redpact/`. Claude Code
  then offers the plugin to everyone who opens the repository.
- `.redpact/stack.json`, if the agent saved a shared project into this
  repository.
- `.redpact/instructions/`, if you added your own
  [agent instructions](./settings.md#agent-instructions).

Local values such as tokens and database URLs are never in these files: they
stay on your machine (see [Local values](./settings.md#local-values)).

## 4. Open the dashboard

```sh
redpact open
```

The dashboard shows every connected repository's worktrees on a Git graph,
with their test runs and work reports. From now on, agents run
`redpact test` in their worktrees and you review their work there.

`redpact status`, run inside a worktree, prints whether it is set up and the
state of its work report.

The dashboard trusts the local machine: anyone who can open a local report
link in a browser on this machine, including other local users, can read it.
