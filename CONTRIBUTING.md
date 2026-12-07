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

Follow the setup in the [README](README.md) and run `redpact guide`.
For a behavior change, first reproduce the problem with a failing test.
Run `redpact test` from the worktree during development and
`redpact test --full` before submitting. If you use the local work-report
workflow, submit the passing result with `redpact result --summary "…"`.
The equivalent standalone checks are in `scripts/check.sh`.

## Cut a release

Tag a commit on `main` with `vMAJOR.MINOR.PATCH`, or `vMAJOR.MINOR.PATCH-rc.N`
for a prerelease, and push the tag. The release workflow refuses any other
tag or a commit not on `main`, then runs the checks, builds the binaries with GoReleaser
(`.goreleaser.yaml`) and publishes them with `checksums.txt` and `install.sh`
to a GitHub Release. Check the configuration locally with
`goreleaser release --snapshot --clean`.

## Submit a pull request

Explain the change, why it is needed and which checks you ran. Include a
screenshot for visible dashboard changes. See [AGENTS.md](AGENTS.md) for
package boundaries and the rules the code must keep.
