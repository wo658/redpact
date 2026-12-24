# Security

## Report a vulnerability

Report it privately on GitHub:
[open a private report](https://github.com/wo658/redpact/security/advisories/new).
Please do not open a public issue for it.

Include the output of `redpact version`, your operating system, the steps that
reproduce the problem and what an attacker gains from it. Remove credentials,
private repository names and personal paths first.

## Supported versions

Fixes go into the newest [release](https://github.com/wo658/redpact/releases).
Older releases get no fixes of their own; `redpact update` installs the
newest one.

## What Redpact protects

A way around any of these is a vulnerability:

- **The runtime is local.** Its API listens on `127.0.0.1`, needs a token or
  the dashboard's own cookie, and refuses requests from other web pages.
- **Local values stay on your machine.** Values you keep with
  `redpact env set` never go into the repository, the CLI prints only their
  names, and values of four characters or more show as `***` in test logs.
- **Agents that Redpact starts are limited.** They run inside their CLI's own
  sandbox, without a sandbox bypass flag, and only Redpact writes to Git for
  them.
- **Work reports are isolated.** A report is HTML an agent wrote, so the
  dashboard shows it in a sandboxed frame that cannot load remote content.
- **Downloads are checked.** `install.sh` and `redpact update` compare the
  archive with the release's `checksums.txt`. Both come from the same GitHub
  release, so this finds a damaged download, not a compromised release.

## What it does not protect against

- **The repository's own commands.** Redpact runs the test, build and app
  commands in `.redpact/settings.json` and the containers a project declares.
  Use it only with repositories whose code you would run yourself.
- **Other people on the same machine.** The dashboard trusts the local
  machine: other local users who can open its address can read it.
- **Secrets that tests print in another form.** Only the exact value is
  hidden in logs, not an encoded or shortened copy of it.
