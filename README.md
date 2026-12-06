# Redpact

Redpact runs the tests of parallel agent worktrees against real dependencies,
records the evidence, compares failures with the base branch and turns the
result into a merge verdict. A human reviews a work report on the Git graph and
merges it, and a Redpact-managed merge agent integrates the branch.

Redpact does not replace your test framework. It runs the commands your project
already has, in the worktree that holds the code, with isolated copies of the
dependencies those tests need.

> Status: early development. Nothing here is released yet.

## Getting started

Redpact needs git, and Docker for the dependency stack. There are no release
builds yet, so install it from a clone of this repository:

```bash
go install ./cmd/redpact
```

Make sure `redpact version` runs this build: an older `redpact` installed
with npm or pnpm may come first on your `PATH`.

Then connect each repository you want agents to test through Redpact:

```bash
cd path/to/your-project
redpact connect
```

`redpact connect` installs a Claude Code skill in `.claude/skills/redpact/`
and writes nothing else. For Codex, run
`redpact skills install --target codex --scope repo` to install the skill in
`.agents/skills/redpact/`. Use `--scope user` to install it for every project.
Start a new agent session in the repository and ask
it to set Redpact up. The agent reads the project and proposes the test
commands, Redpact runs each one once to check it, and the agent shows you the
result and asks before Redpact writes `.redpact/settings.json`.

Commit both folders. From then on agents run `redpact test` in their
worktrees. Open a local report link directly in a browser tab, or run
`redpact open` to open the dashboard. Direct browser access trusts the
local machine, including its other local users.

## Your own instructions

Agents learn how to work with Redpact from `redpact guide`, and the agents
Redpact starts from their prompts. To add your own instructions, such as the
language to write in, put Markdown files in:

- `~/.redpact/instructions/` for every repository on your machine;
- `.redpact/instructions/` in a repository, committed, for everyone who
  works in it.

They are added after Redpact's own text, the repository's after yours, and
win over it on how to work and write. They never replace Redpact's rules on
testing, approving and merging. See
[decision 0025](docs/decisions/0025-instruction-layers.md).

## Development

```bash
go build ./...
go test ./...
```

## License

Apache License 2.0. See [LICENSE](LICENSE).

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

See [CONTRIBUTING.md](CONTRIBUTING.md) for the dashboard build and development checks.
