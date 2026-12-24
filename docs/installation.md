---
title: Installation
description: Install Redpact on macOS or Linux, keep it up to date, or build it from source.
---

## Requirements

- macOS or Linux, on x86-64 or ARM64.
- Git.
- Docker, running, for tests that use a container workspace or services.
  Tests that run on the host without services do not need it.
- A coding agent to do the work: Claude Code or Codex.
- The `claude` CLI, signed in, for the agents Redpact starts itself: the
  Ask chat beside a report and the merge agent that resolves conflicts.

`redpact doctor` checks Git, the programs your declared tests call, Docker
and the agent CLIs, and says how to install what is missing.

## Install script

```sh
curl -fsSL https://raw.githubusercontent.com/wo658/redpact/main/install.sh | sh
redpact version
```

The script downloads the newest
[release](https://github.com/wo658/redpact/releases/latest) for your system,
checks it against the release's `checksums.txt` and installs the `redpact`
binary to `~/.local/bin`. If that folder is not on your `PATH`, the script
prints the line to add to your shell profile.

Two environment variables change what it does:

| Variable | Default | Effect |
| --- | --- | --- |
| `REDPACT_INSTALL_DIR` | `~/.local/bin` | The folder to install into. |
| `REDPACT_VERSION` | `latest` | The release tag to install, for example `v0.14.0`, or `edge` for the [newest build of `main`](#edge-builds). |

```sh
curl -fsSL https://raw.githubusercontent.com/wo658/redpact/main/install.sh | REDPACT_INSTALL_DIR=/usr/local/bin sh
```

Then open the dashboard:

```sh
redpact open
```

`redpact open` starts the background runtime if it is not running and opens
the web UI in your browser.

## Ask your coding agent to install it

You can also paste this into Claude Code or Codex, opened in the repository
you want to test:

```text
Install Redpact and set it up for this repository.
1. Install the app, unless `redpact version` already works:
   `curl -fsSL https://raw.githubusercontent.com/wo658/redpact/main/install.sh | sh`
   If it says its folder is not on PATH, call redpact by its full path.
2. Install the redpact plugin:
   `claude plugin install redpact --marketplace wo658/redpact --scope project`
   for Claude Code, or
   `codex plugin marketplace add wo658/redpact && codex plugin add redpact@redpact`
   for Codex.
3. Read the plugin's skills/redpact/SKILL.md and references/install.md and
   follow them from "Check the machine". Ask me before applying the settings.
```

The agent runs the install script above, adds the plugin, checks the machine
and sets the repository up as [Connect a repository](./connect.md) describes.

With the plugin alone, the agent does not install the app: it gives you the
[install page](https://redpact.dev/en/download/) and goes on once you have it.

## Updates

- **Dashboard:** Redpact looks for a new release once a day and shows
  "Update available" in the sidebar. Install it from Settings → Machine.
- **Terminal:** `redpact update` installs the newest release.
  `redpact update --check` only says whether there is one.

A running runtime restarts on the new release once its runs end.

Releases follow SemVer from `v0.1.0`. Before 1.0, a minor release may change
commands or settings.

### Edge builds

Edge is the newest build of `main`. It is replaced every time a feature or a
fix is merged, before that change is part of a release, so it may be less
stable. Install it by setting `REDPACT_VERSION`:

```sh
curl -fsSL https://raw.githubusercontent.com/wo658/redpact/main/install.sh | REDPACT_VERSION=edge sh
```

An edge build has a version such as `v0.2.0-edge.4`. The dashboard and
`redpact update` then offer the next edge build instead of the next release.
To go back to releases, run the install script again without
`REDPACT_VERSION`. That release may be older than the edge build you had, and
may not read data the newer build wrote.

## Other ways to install

### `go install`

With Go 1.26.5 or later:

```sh
go install github.com/wo658/redpact/cmd/redpact@latest
```

This build has the command line but no dashboard.

### From source, with the dashboard

You need Git, Go and Node.js 24 with npm:

```sh
git clone https://github.com/wo658/redpact.git
cd redpact
(cd web && npm ci && npm run build)
go install -tags webdist ./cmd/redpact
```

## Where Redpact keeps its data

Redpact keeps its runs, logs, reports and machine settings in `~/.redpact`.
Set `REDPACT_HOME` to use another folder.
