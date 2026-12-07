# Redpact

Redpact runs each agent worktree’s existing test commands against isolated
dependencies. It compares failures with the base branch and records the logs
and verdict in a work report. Review the report on the Git graph, then request
a merge to have a Redpact-managed agent integrate the branch.

## Install

Redpact runs on macOS and Linux. Start Docker before running tests that use a
container workspace or services.

### Ask your coding agent

Paste this into Claude Code or Codex, opened in the repository you want to
test:

```text
Install Redpact and set it up for this repository.
1. Install it: curl -fsSL https://raw.githubusercontent.com/wo658/redpact/main/install.sh | sh
   Put the folder it reports on PATH if needed and check with `redpact version`.
2. Install the skill in this repository: `redpact connect` for Claude Code, or
   `redpact skills install --target codex --scope repo` for Codex.
3. Read `redpact guide setup` and follow it. Ask me before applying the settings.
```

The agent proposes the test commands, Redpact runs each one once to check
it, and the agent asks you before Redpact writes `.redpact/settings.json`.

### Install it yourself

```sh
curl -fsSL https://raw.githubusercontent.com/wo658/redpact/main/install.sh | sh
redpact version
redpact open
```

The script downloads the newest
[release](https://github.com/wo658/redpact/releases/latest) for your system,
checks it against `checksums.txt` and installs it to `~/.local/bin`. Set
`REDPACT_INSTALL_DIR` to install elsewhere and `REDPACT_VERSION` (for example
`v0.1.0`) to pick a release. `redpact open` opens the dashboard in your
browser.

Every change to `main` that adds a feature or fixes a bug is released as the
next version. The dashboard looks for a new release once a day, shows
"Update available" in the sidebar and installs it from Settings → App →
Version. `redpact update` does the same from the terminal, and
`redpact update --check` only says whether there is one. The runtime restarts
on the new release once its runs end.

With Go 1.26.5 or later you can also run
`go install github.com/wo658/redpact/cmd/redpact@latest`. That build has the
CLI but no dashboard.

To build from source with the dashboard, use Git, Go and Node.js 24 with npm:

```sh
git clone https://github.com/wo658/redpact.git
cd redpact
(cd web && npm ci && npm run build)
go install -tags webdist ./cmd/redpact
```

Releases follow SemVer from `v0.1.0`; before 1.0 a minor release may change
commands or settings.

## Try the Kotlin demo

For a configured example, follow the [Kotlin demo quick start](https://github.com/wo658/redpact-demo-kotlin#run-with-redpact).
It provisions a MySQL service and runs a migration check using the project's Gradle wrapper.

## Connect your own repository

Skip this if your agent already did it. From the checkout you want to test, install the skill for your agent.

| Agent | Command | Installed directory |
| --- | --- | --- |
| Claude Code | `redpact connect` | `.claude/skills/redpact/` |
| Codex | `redpact skills install --target codex --scope repo` | `.agents/skills/redpact/` |

For a user-wide Codex installation, use `--scope user`.

Start a new agent session in the repository and ask
it to set Redpact up. The agent reads the project and proposes the test
commands, Redpact runs each one once to check it, and the agent shows you the
result and asks before Redpact writes `.redpact/settings.json`.

Commit the repository skill (if installed locally) and the generated settings. From then on agents run `redpact test` in their
worktrees. Open a local report link directly in a browser tab, or run
`redpact open` to open the dashboard. Direct browser access trusts the
local machine, including its other local users.

## Workflow reference

### Record exploratory HTTP requests

With the application running, start an exploration from its worktree. Use the
URL the application is listening on. For example:

```sh
redpact explore start "Duplicate waitlist entry"
redpact explore curl -i --json '{"user":"one"}' http://localhost:8080/waitlist
redpact explore curl -i --json '{"user":"one"}' http://localhost:8080/waitlist
redpact explore finish --result pass --note "The second request returned 409."
```

Open the checkout's Tests tab to read the session. Refresh an open tab after
recording. Each worktree can have one active exploration. Finish without a
result to save an observation. Sessions are independent of full runs and
merge verdicts. The curl command accepts one HTTP(S) URL and literal data,
method and header options (`-d`, `--data-raw`, `--json`, `-X`, `-H`, `-i`).
Request and response bodies are stored locally up to 16 KiB each and may
contain sensitive values. Headers and URL query strings are omitted from
stored evidence.

### Customize agent instructions

Agents learn how to work with Redpact from `redpact guide`, and the agents
Redpact starts from their prompts. To add your own instructions, such as the
language to write in, put Markdown files in:

- `~/.redpact/instructions/` for every repository on your machine;
- `.redpact/instructions/` in a repository, committed, for everyone who
  works in it.

They are added after Redpact's own text, the repository's after yours, and
win over it on how to work and write. They never replace Redpact's rules on
testing and merging.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for the development workflow and checks.

## License

Apache License 2.0. See [LICENSE](LICENSE).
