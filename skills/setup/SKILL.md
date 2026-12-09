---
name: redpact-setup
description: Set Redpact up for a repository or for a project of several repositories that share services, through redpact setup and redpact project commands. Use when the user asks to set Redpact up, to connect repositories into one project, or to let one repository's tests use another repository's infrastructure or app.
---

# Setting Redpact up

Do this only when the user asks. Every agent, whether the user's own or one
Redpact starts, sets Redpact up through these commands and nothing else: you
propose, Redpact checks and writes, and the user agrees in the conversation.
Never write `.redpact/settings.json`, `.redpact/stack.json` or anything in
Redpact's data folder yourself.

There are two things to set up:

- **A repository's settings** (`.redpact/settings.json`): the test commands
  Redpact runs in it. Every repository needs them.
- **A project** (a service list): repositories that share services. Set one
  up when the user asks for it, or when a repository's tests need a database,
  broker or app that another repository defines. A repository that shares
  nothing needs no project.

## A repository's settings

1. `redpact setup scan` — prints `candidates`: test commands guessed from the
   build files. They are a starting point, not an answer.
2. Read the repository's README, build scripts, `package.json` scripts and CI
   workflows. Keep the commands the repository really uses; add what the guess
   missed, such as integration tests, linters and type checks; drop what does
   not apply. For new settings, setup checks omitted workspaces in a container and
   saves the checked image on apply. When editing existing
   settings, preserve the execution mode unless the user requests a change.
   Prefer the repository's own wrappers (`./gradlew`, `npm run`).
3. Write the proposal to a file outside `.redpact/`, for example
   `/tmp/redpact-settings.json`, in the format under Settings in
   `redpact guide`; `redpact schema settings` prints every key. Every test is `in-process` for now. Add `paths` where a
   test clearly covers one part of the repository, and `changeCommand` only
   where the repository's own tool can select cases by change; leave both out
   when unsure.
4. `redpact setup check <file>` — Redpact runs every test once in this
   worktree and prints `state` and, per test, `result`, `exitCode` and
   `logTail`. Command output streams to stderr.
   - `passed`: every command exited 0.
   - `failing`: every command ran, but some exited non-zero.
   - `broken`: a command could not run (exit 126 or 127, timed out or
     canceled). Fix the proposal, or ask the user to install the missing
     tool, and check again.
5. Show the user the proposal and the check result, and ask whether to write
   it. For `failing`, say which tests fail and why, and ask whether to keep
   them as they are.
6. Only after the user agrees: `redpact setup apply <file>`, with
   `--accept-failed` when they agreed to keep failing tests. Apply writes
   only the checked proposal, including any resolved workspace image, and never replaces existing
   settings unless you pass `--replace` because the user asked.
7. Tell the user to commit `.redpact/settings.json`.

## A project

A project is a set of repositories and one list of services that any test in
any of them names with `uses`. A service comes from a Compose file one of the
repositories already has, from an image, from an address Redpact does not
start, or from one of the repositories' apps. No repository has to be an
infrastructure repository.

1. Ask the user which repositories belong to the project, unless they said.
   A repository belongs to at most one project.
2. `redpact project scan <dir>...` with a folder of each repository. It
   prints `repos` (the name each repository gets and its root), `candidates`
   (each service a Compose file at a repository's root defines, with a
   `problem` when Redpact cannot use it as it is), a `draft` list and
   `warnings`, such as a test whose `uses` names a service no Compose file
   defines.
3. Edit the draft, in the format below, and write it to a file outside
   `.redpact/`, for example `/tmp/redpact-project.json`:
   - Keep the Compose services the tests need; drop the rest.
   - Add an `app` entry for each repository whose app another repository's
     tests need, with the services that app `uses`.
   - Add an inline entry (`provider`, `image`) for a service no file defines,
     and an `external` entry for an address with its variants.
   - Override values with `env`; change an image or command in the Compose
     file itself, not in the list.
4. `redpact project check <file>` — validates the list on this machine: each
   repository is a git repository root on this machine and in no other
   project, each Compose service can be read and used, and every member
   test's `uses` resolves, including what the apps it names use. It prints
   `state` (`passed` or `broken`), `problems` under each of `repos`,
   `services` and `tests`, and per test the services it would get. It starts
   nothing (`started` is false).
   - Fix every problem and check again.
   - A Compose variable that is not set: tell the user its name and where;
     never set or ask for its value.
5. Show the user the list and the check result, and ask whether to keep it.
   Only after they agree: `redpact project apply <file>`. It keeps the list
   on this machine, only when it is exactly what the last check passed, and
   never replaces an existing project unless you pass `--replace` because the
   user asked.
6. To share the project with the team, ask the user which repository should
   hold it, then run `redpact project save <name>` inside that repository.
   It writes `.redpact/stack.json` with every repository named by its origin
   remote URL; a repository without one fails with `no_remote`, so ask the
   user to add it. Tell the user to commit `.redpact/stack.json`.
7. Draw the project's architecture and hand it in (below). Draw it again
   whenever the list changes.

### Drawing the architecture

People see the project under Infra, Architecture as one picture you draw:
which repositories' tests use which services, which services are apps of
which repository, and which are shared or external. Redpact shows your page
as it is, with the time you handed it in; it does not check what it says,
so draw only what the list and the repositories show.

1. Read the project's list and each member's `.redpact/settings.json` (its
   tests' `uses`). Do not guess services that are in neither.
2. Write one self-contained HTML file outside the repositories, for example
   `/tmp/redpact-architecture.html`:
   - Draw with inline `<svg>` and a `<style>` block. Give the `<svg>` a
     `viewBox`, a `role="img"` and an `aria-label` that says in words what
     it shows.
   - No scripts, no external files, fonts or images: the page is shown in a
     sandbox that runs no script and loads nothing from elsewhere. An image
     must be a `data:` URL.
   - At most 1 MiB. Shapes and text, not screenshots.
   - Name repositories and services exactly as the list does. Put the
     repositories whose tests run on one side, the services on the other,
     an arrow from each test repository to each service it uses, and mark
     apps, shared services and external ones apart.
   - Give the page its own light background and text colours; it is not
     styled by Redpact.
3. Inside any worktree of one of the project's repositories, run
   `redpact project diagram <file.html>`. It replaces the project's previous
   diagram and prints `project`, `updatedAt` and `link`.
4. Tell the user it is under Infra, Architecture, or give them `link`.

A repository that belongs to no project gets a diagram of its own the same
way, run inside it.

### Running the tests in a container

Choose a workspace image that provides every proposed check's toolchain.
Use the project's CI image or match its pinned tool versions. Include any
dependency installation the commands need on a clean volume. If the user
prefers the host, or a required tool or service runs only on the host,
set `workspace` to `null` for host execution. If omitted in new settings,
setup selects an image from the detected build files. For mixed or unknown
toolchains the default is Alpine with a shell; specify an image containing
all required tools when the checks need more.

```json
"workspace": {
  "image": "eclipse-temurin:21-jdk",
  "cache": ["/root/.gradle"],
  "include": ["config/local.yml"],
  "docker": false
}
```

- `image`: an image with `sh`, `tar`, `xargs` and the project's toolchain.
  Pick the one the repository's CI uses when there is one. Redpact pulls it
  but never builds it.
- `keep`: `session` (default) keeps the workspace and its container services
  for this worktree. Set `run` for disposable containers.
- `idle`: how long an unused session runs before its containers stop
  (default `30m`). A later run restarts them with their data.
- `cache`: absolute paths outside `/workspace` where the build tool keeps
  downloads (`/root/.gradle`, `/root/.m2`, `/root/.npm`), kept between runs.
- `include`: files Git ignores that the tests need. Keep secrets in local
  values (`redpact env set`) instead.
- `docker`: `true` only when the tests start containers themselves, such as
  Testcontainers.

Each test's `dir` becomes `/workspace/<dir>` in the container. The first run
copies every file; later runs copy only what changed, and build output stays
in the volume. A full run recreates the workspace and its kept services,
including their data. Repository cache volumes survive. Check the
proposal with `redpact setup check`, which runs it in the proposed container.

### What a run starts

Once the project is applied, `redpact test` and `redpact setup check` start
what a test's `uses` names before its command, in order (what an app uses
first). With a workspace session the worktree keeps its container services
between tests and runs. Host tests and `keep: run` clean up after each test.

- Compose and inline containers run on the Docker engine, each port
  published on a random host port, and are ready when the healthcheck
  (Compose) or `ready` (inline) passes and every port accepts a connection.
  Docker accepts on a published port before the server inside does, so give
  every database or broker a healthcheck or `ready`. Bind mounts inside the
  repository are mounted. Check the service's declared mounts when deciding
  where its data will live.
- A test of the Compose file's own repository reads the file from its
  worktree; other repositories' tests read it from that repository's
  checkout on this machine.
- An app runs on this machine: `build`, then `command` from its
  repository's `app` settings, with a free port in `PORT`. For a test in
  another repository it is the app repository's base branch (or `pin:`),
  built once per commit; for a test in the app's own repository it is that
  worktree's code, built every run.
- The test, and every app, gets for each service it uses
  `<NAME>_HOST`, `<NAME>_PORT`, `<NAME>_PORT_<N>` per container port and,
  for an app or process, `<NAME>_URL` (`NAME` is the service name in
  capitals with `-` as `_`), plus the entry's `exports`. The test's own
  `env.set` wins over them.
- An external service gives its `env` and its variant's, and the
  variant's `secrets` from the repository's local values
  (`redpact env set <NAME>`, which the user runs).
- A service that cannot start fails the test as `runner_failed`, with the
  reason in `detail` (and a container's last log lines). An app's own
  output is in the test's log, each line marked `[<service>]`.

### Seed a container service's data

Add `"snapshot": {"volume": "/data", "prepare": "seeds/redis.sh"}`
to a Redis service entry with `"ready": "redis-cli ping"`. For example,
commit a self-contained script that runs `redis-cli set counter 40` and
`redis-cli save`. For inline services the script belongs to the repository
under test. For Compose it belongs to the repository defining the service.
Use an image with sh and tar and a ready check that works inside the
container. Snapshot services support one data directory and no host bind mounts.

Redpact initializes a private builder with the script and copies its
cleanly stopped data into new service instances. Unchanged base inputs
share the archive; changes to the script or Compose definition prepare
private data. Editing a seed invalidates a kept instance. A full run
restores the initial data; checks on a kept instance may see earlier writes.

### A repository's app

A repository whose app another test needs (its own or another
repository's) describes it in `.redpact/settings.json`:

```json
"app": {
  "build": "./gradlew bootJar",
  "command": "java -jar build/libs/app.jar",
  "env": {"SERVER_PORT": "{port}"},
  "ready": {"path": "/actuator/health", "timeout": "90s"}
}
```

`command` must listen on the port Redpact gives it, in `PORT` or through
`env` (`{host}` and `{port}` are filled in), and read every service address
from its environment. Without `ready.path`, Redpact waits for the port to
accept connections. Check it with `redpact setup check` on a test that names
the app. The app's settings are read from the code it runs, so another
repository's tests use them once they are on its base branch.

### Project list format

`redpact schema stack` prints the list's JSON Schema.

```json
{
  "name": "community",
  "repos": {
    "channel-api": "/src/channel-api",
    "auth-service": "/src/auth-service",
    "web": "/src/web"
  },
  "services": {
    "mysql":    {"from": "channel-api/docker-compose.yml",
                 "exports": {"DATABASE_URL": "jdbc:mysql://{host}:{port:3306}/app"}},
    "kafka":    {"from": "channel-api/docker-compose.yml",
                 "env": {"KAFKA_TOPIC": "notify"}},
    "postgres": {"provider": "container", "image": "postgres:17", "ports": [5432],
                 "env": {"POSTGRES_PASSWORD": "test"}, "ready": "pg_isready -U postgres"},
    "llm":      {"provider": "external",
                 "variants": {"mock": {"env": {"LLM_URL": "http://localhost:4010"}},
                              "api":  {"secrets": ["LLM_API_KEY"]}}},
    "api":      {"app": "channel-api", "uses": ["mysql", "kafka"]},
    "auth":     {"app": "auth-service", "source": "pin:v1.4",
                 "uses": ["postgres", "kafka", "llm=mock"]}
  }
}
```

- `name`: the project's name: lowercase letters, digits, `-` and `_`.
- `repos`: each repository's name and where it is. In a list on this machine
  it is the repository root's path; `redpact project save` replaces it with
  the origin remote URL.
- `services.<name>`: exactly one source:
  - `from`: `<repository>/<path>` of a Compose file. The entry reads the
    Compose service of the same name, or the one `service` names. Redpact
    rejects Compose keys it cannot honour, such as `build`, extra networks
    and bind mounts outside the repository.
  - `provider`: `container` with `image` (and `ports` to publish, `ready`
    to wait on; `command` is split on spaces, without quoting), `process` with `command` (run on this machine with a port
    in `PORT`), or `external` with optional `variants` (each with `env` and
    `secrets`; the first is the default).
  - `app`: a repository's app. `source` says which code a test of another
    repository runs: `base` (the default, the repository's base branch) or
    `pin:<revision>`. A test in the app's own repository runs its worktree's
    code. `uses` lists the services the app needs; a test that names the app
    gets them too.
- `env`: the service's own environment, on top of what the source gives.
- `exports`: what tests and apps that use the service get, with `{host}`,
  `{port}` (the main port) and `{port:N}` (container port N) filled in.
- A test names services in its settings with `uses`, as `name` or
  `name=variant`. A service reached by several paths is started once.

Unknown keys are rejected, and `uses` may not form a cycle.

## Error codes

| Code | What to do |
|---|---|
| `no_worktree` | pass folders inside the project's git repositories, or run inside one |
| `settings_invalid`, `list_invalid` | fix the proposal as `error.message` says and check again |
| `not_supported` | leave out what this version cannot do, as `next` says |
| `not_checked` | run the check on exactly the file you apply |
| `check_failed` | read the last check, fix the proposal and check again |
| `settings_exist`, `list_exists`, `stack_exists` | pass `--replace` only if the user asked to replace it |
| `no_list` | apply the project first |
| `not_member` | run `project save` inside one of the project's repositories |
| `no_remote` | ask the user to add an origin remote to the repositories named |
| `page_unreadable`, `invalid_request` | write the diagram to a file that is not empty and pass its path |
| `too_large` | make the page smaller than 1 MiB: SVG shapes, no embedded images |
