# Contributing to Redpact

Describe the worktree workflow you want to improve. For a bug, include the
command you ran, the expected result and the observed result. Remove credentials,
private repository names and personal paths from any logs you share.

## Build and check a change

Use the Go version in go.mod, Node.js 24 and Docker. To install a local build
that includes the dashboard, run these commands from the repository root:

```sh
(cd web && npm ci && npm run build)
go install -tags webdist ./cmd/redpact
docker build -t redpact-dev:go1.26.5-node24 .redpact
```

Follow the setup in the [README](README.md) and install the redpact plugin.
For a behavior change, first reproduce the problem with a failing test.
Run `redpact test` from the worktree during development and
`redpact test --full` before submitting. If you use the local work-report
workflow, submit the passing result with `redpact result --summary "…"`.
The equivalent standalone checks are in `scripts/check.sh`.

The web UI's API types in `web/src/api/generated/` are generated from the Go
types the runtime sends. After changing one of those types, regenerate them
from the repository root; `go test` fails until you do:

```sh
go tool -modfile=tools/go.mod tygo generate
```

## Commit messages

The release number is read from commit messages, so every commit subject
follows Conventional Commits:

```text
<type>[(<scope>)][!]: <description>
```

| Type | Use it for | Release |
| --- | --- | --- |
| `feat` | a new capability for users | minor |
| `fix` | a bug fix | patch |
| `perf` | a faster or lighter path with the same behavior | patch |
| `refactor`, `docs`, `test`, `build`, `ci`, `chore`, `revert` | everything else | none |

Mark a breaking change with `!` after the type or scope, or with a
`BREAKING CHANGE: <what breaks>` line in the body. It raises the major
version from 1.0 on, and the minor version before 1.0. The scope is a lower
case word such as `runner` or `web`. Merge and revert subjects that Git
writes are accepted as they are. When a pull request is squashed, its title
becomes the subject, so give the title the same form.

The `commit-msg` hook in `.githooks/` checks each message, and CI checks the
commits of every pull request and push to `main` with
`scripts/check-commits.sh`.

## Releases

Every push to `main` that passes CI and holds a `feat`, `fix`, `perf` or
breaking commit since the last release replaces the `edge` prerelease, the
newest build of `main`. `scripts/edge-version.sh` names it, for example
`v0.2.0-edge.4`.

A maintainer cuts a release by running the Release workflow from the Actions
tab on `main`. `scripts/next-version.sh` reads the commits since the last
release and picks the next version; run it locally to see the number first.
For a prerelease, push a `vMAJOR.MINOR.PATCH-rc.N` tag on a `main` commit by
hand. The workflow refuses any tag that is not SemVer or not on `main`.

Both build the binaries with GoReleaser (`.goreleaser.yaml`) and publish them
with `checksums.txt`, `install.sh` and `version.txt`. `redpact update` and the
dashboard read `version.txt` to offer the next build: an edge build follows
`edge`, any other the newest release.

Check the GoReleaser configuration locally with
`goreleaser release --snapshot --clean`.

## Submit a pull request

Explain the change, why it is needed and which checks you ran. Include a
screenshot for visible dashboard changes. See [AGENTS.md](AGENTS.md) for
package boundaries and the rules the code must keep.
