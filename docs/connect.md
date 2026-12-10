---
title: Connect a repository
description: Install the agent skill in a repository and have your coding agent set Redpact up.
---

Connecting a repository takes two steps: install a skill that tells your
coding agent to use Redpact, then ask the agent to set Redpact up. You never
write the settings by hand: the agent proposes them, Redpact checks them, and
you agree before they are written.

## 1. Install the skill

Run this from a checkout of the repository you want to test. It uses the
[skills](https://github.com/vercel-labs/skills) command line, which needs
Node.js:

| Agent | Command | Installed to |
| --- | --- | --- |
| Claude Code | `npx skills add wo658/redpact --skill redpact -a claude-code` | `.claude/skills/redpact/` |
| Codex | `npx skills add wo658/redpact --skill redpact -a codex` | `.agents/skills/redpact/` |

Add `-g` to install the skill for your user, under your home folder, instead
of one repository. Without Node.js, copy
[`skills/redpact/SKILL.md`](https://github.com/wo658/redpact/blob/main/skills/redpact/SKILL.md)
to the folder in the table yourself.

The skill is short: it tells the agent to run `redpact guide`, which prints
the instructions that match the installed `redpact` version. So an older copy
of the skill keeps working after you update Redpact, and you may edit it:
Redpact never writes or replaces it.

`redpact connect`, run in the repository, says whether it has the skill for
Claude Code and settings yet, and prints the command that installs the
skill. The Skills group in the dashboard's Settings › App says, for each
coding agent, whether it is installed for you, and gives the command that
installs it where it is not.

## 2. Ask the agent to set Redpact up

Start a new agent session in the repository, so it loads the skill, and ask
it to set Redpact up. The agent follows `redpact guide setup`:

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
- The repository skill, if you installed it without `-g`:
  `.claude/skills/redpact/` or `.agents/skills/redpact/`.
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

`redpact status`, run inside a worktree, prints whether it is set up and what
to do next.

The dashboard trusts the local machine: anyone who can open a local report
link in a browser on this machine, including other local users, can read it.
