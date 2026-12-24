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
codex plugin marketplace add wo658/redpact
codex plugin add redpact@redpact
```

## Examples

Ask your agent in your own words, for example:

- **"Set Redpact up for this repository."** The agent finds the test commands
  the project already has, asks before Redpact runs them once and shows you
  the settings. It writes them after you agree.
- **"Fix the login redirect loop in a new worktree and send me a report."**
  The agent works on a branch of its own, runs the tests through Redpact and
  submits a work report. You read it in the dashboard, then merge the branch
  or ask for changes there.
- **"Is this branch ready to merge?"** The agent runs every default test and
  tells you the verdict, with the failures the base branch already has kept
  apart from the new ones.

## Requirements

- The Redpact app, which you install yourself: the
  [install page](https://redpact.dev/en/download/) has the command. It is one
  file in `~/.local/bin`. The plugin never installs or updates it. When it is
  missing, the agent tells you so and uses the project's own test commands.
- macOS or Linux, on x86-64 or ARM64, with Git. Docker for tests that use containers.

## What it runs

The plugin is text only: it has no hooks, scripts or MCP servers. It tells the
agent to run the `redpact` command, in repositories that have
`.redpact/settings.json` or when you ask for Redpact. That command runs:

- **Your tests:** the commands your repository declares in
  `.redpact/settings.json`, with the apps and services they name, in containers
  or as processes on this machine. A failed command also runs on the base
  branch, to compare.
- **A background process,** `redpact serve`: the first command that needs it
  starts it, and it serves the dashboard to this computer only. The agent asks
  you before Redpact runs on this computer for the first time. It stays running
  until you restart the computer or stop it with `pkill -f "redpact serve"`.
- **Docker containers and volumes,** when your settings use them. By default they
  are kept between runs, stop when idle, and are removed after the merge, after
  7 days without use, when the worktree is gone, or with `redpact release`. A
  full run deletes them with their data and starts fresh ones. Dependency caches
  and pulled images stay until you remove them with Docker. With `"docker": true`, which the agent sets only after you agree,
  your tests can control Docker.
- **The app of your base branch,** when you start it or agree to it. It runs
  until someone stops it: Redpact rebuilds it when the branch moves and brings it
  back when Redpact restarts.
- **The `claude` CLI you are signed in to,** only when you ask in the dashboard:
  for a merge that then conflicts or breaks tests, for a question to an agent,
  or to sign in. It uses your account. No API keys are needed.

When a merge you asked for conflicts, a merge agent resolves it in code. Redpact
tests the result and, by default, merges it into your local target branch. With
`delivery.conflicts` set to `review`, it puts the merge on your own branch for
you to read first, and only then also resolves conflicts for a pull request.

Redpact writes `.redpact/settings.json` or `.redpact/stack.json` in your
repository, and the agent asks you before it has Redpact do so. Redpact merges, pushes or opens a pull request
only when you ask for that in the dashboard.

The agent also reads notes you or your team keep as Markdown files in
`~/.redpact/instructions/` and the repository's `.redpact/instructions/`, and a
style file for reports if the settings name one. These are local files; nothing
is fetched. When you ask for it, the agent also lists the services several of
your repositories share and draws them as a page for the dashboard.

## Your data

**Redpact sends its developer no data.** It has no account, no online service of
its own and no telemetry. What it stores stays on your computer, unless you ask
for a pull request, which carries the branch and the work report's text.

It keeps these in `~/.redpact` until you delete them there:

- runs, test logs, work reports and settings, with the paths of your worktrees;
- your questions to agents and full logs of their work, which can quote your
  code;
- copies of your base branch's code, the apps built for tests and prepared
  service data, such as a seeded database;
- the names of commit authors, read from your repository's Git history to show
  who made a change;
- the request and response bodies an agent records with `redpact explore` while
  trying out your app: the first 16 KiB of each, without headers or query
  strings. They are not masked and can hold whatever your app returns;
- values you keep with `redpact env set`, such as a database password. They are
  given to your repository's tests and apps as environment variables. The
  agent is told never to read or ask for them. Test logs show `***` in their
  place when they have four characters or more;
- a `claude` token, if you sign in through the dashboard, in `config.json`, which
  only your user can read.

Redpact merges in worktrees of its own in `~/.redpact-merge`, and unpacks the
skills for the agents it starts into your user cache folder.

It uses the network for these:

- **GitHub releases:** the app and its updates come from there. A running
  Redpact asks once a day for the newest version number, and sends nothing about
  you or your code with it. It installs an update only when you ask.
- **Your Git remote:** when you ask for a pull request, Redpact fetches from the
  remote, pushes the branch and opens the pull request with the `gh` CLI, then
  asks GitHub about it once a minute while it is open. It checks your `gh`
  sign-in when you ask for one and when you open a branch in the dashboard whose
  `origin` is on GitHub. When you say that work goes out as a
  pull request, the agent fetches the target branch first.
- **Container registries:** Docker pulls the images your project names, or a
  default one that setup proposes.
- **Your app:** requests the agent sends with `redpact explore`, to the app under
  test or an address you named.
- **Your coding agent:** what the agent reads, such as code and test logs, goes
  to its provider under your own account, as it does without Redpact.

The commands your repository declares can reach whatever they reach when you
run them yourself.

## Help

Ask a question or report a bug in
[GitHub issues](https://github.com/wo658/redpact/issues). For a security
problem, see [SECURITY.md](https://github.com/wo658/redpact/blob/main/SECURITY.md).

## License

Apache-2.0
