# Setting Redpact up

Contents: Before you start; A repository's settings; The base branch and
its app; A project (Drawing the architecture,
Running the tests in a container, What a run starts, Seed a container
service's data, A repository's app, Project list format); Settings format.
Errors of these commands are in [errors.md](errors.md).


Do this only when the user asks. Set Redpact up through these commands and nothing else: you
propose, Redpact checks and writes, and the user agrees in the conversation.
Never write `.redpact/settings.json`, `.redpact/stack.json` or anything in
Redpact's data folder yourself.

A request to set Redpact up covers all of this, as far as the repository
has it:

- **The settings** (`.redpact/settings.json`): the test commands Redpact
  runs and, when the repository has an app to run, how to start it (`app`).
  Every repository needs them.
- **A project** (a service list): the services and apps the dashboard shows
  under Infrastructure. A repository needs one when it has an app, or when
  its tests or app need a database, broker or another repository's app, even
  if it shares them with no other repository. One with neither needs none.
- **The architecture diagram** of that project.
- **The base branch**, and the app running at its tip, which the user then
  starts and stops under Infrastructure.

Work in this order: propose the settings, the service list and the base
branch together, so the user agrees once to what you will try and once to
what is written. When a test `uses` a service, check and apply the list before
`redpact setup check`, which starts that service. Then the diagram, and last
the base branch and its app. When the user asked for one part only, do that
part. Tell the user which parts you left out and why.

## Before you start

- `redpact doctor --json` checks the machine
  ([commands.md](commands.md#redpact-doctor)). Settle an `error` with the
  user before going on. The `docker` warning stops only tests that use a
  container or services: the user starts Docker, or agrees to run the tests
  on this machine with `"workspace": null`.
- `redpact connect`, run in the repository, writes nothing and prints `repo`
  and `settings.found`; the other fields need no action. When it is true, someone
  already set the tests up: run `redpact test --full`, tell the user the
  verdict as it is, and offer the parts that are missing, such as the project
  or the base branch's app.
  `no_worktree` means this folder is not in a git repository: ask which one
  to set up.

## A repository's settings

1. `redpact setup scan` — prints `candidates`: test commands guessed from the
   build files. They are a starting point, not an answer. `compose` names the
   Compose files at the root and one folder below, when there are any.
2. Read the repository's README, build scripts, `package.json` scripts and CI
   workflows. Keep the commands the repository really uses; add what the guess
   missed, such as integration tests, linters and type checks; drop what does
   not apply. When new settings leave `workspace` out, setup
   picks a container image, checks in it and saves it on apply. When editing existing
   settings, preserve the execution mode unless the user requests a change.
   Prefer the repository's own wrappers (`./gradlew`, `npm run`).
3. Write the proposal to a file outside `.redpact/`, for example
   `/tmp/redpact-settings.json`, in the format under Settings format below; `redpact schema settings` prints every key. Every test is `in-process` for now. Add `paths` where a
   test clearly covers one part of the repository, and `changeCommand` only
   where the repository's own tool can select cases by change; leave both out
   when unsure. When the repository has an app a person can open or call,
   add `app` (A repository's app, below), taken from how its scripts or
   Dockerfile start it. The app needs a `workspace` image with its toolchain.
4. Show the user the commands you propose, and the image Docker will pull for
   them if there is one, and ask whether to try them. After
   a yes, run `redpact setup check <file>`: Redpact runs every test once in this
   worktree and prints `state` and, per test, `result`, `exitCode` and
   `logTail`. Command output streams to stderr.
   - `passed`: every command exited 0.
   - `failing`: every command ran, but some exited non-zero.
   - `broken`: a command could not run (exit 126 or 127, timed out or
     canceled). Fix the proposal, or ask the user to install the missing
     tool, and check again. When `detail` says the workspace container cannot
     start for lack of Docker, the user starts Docker or agrees to
     `"workspace": null`.
5. Show the user the proposal and the check result, and ask whether to write
   it. For `failing`, say which tests fail and why, and ask whether to keep
   them as they are.
6. Only after the user agrees: `redpact setup apply <file>`, with
   `--accept-failed` when they agreed to keep failing tests. Apply writes
   only the checked proposal, including any resolved workspace image, and never replaces existing
   settings unless you pass `--replace` because the user asked.
7. Tell the user to commit `.redpact/settings.json`, unless they keep it out
   of Git; then it belongs in the main worktree. Then run
   `redpact test --full`, tell them the verdict, and say that `redpact open`
   shows the run in the dashboard.

## The base branch and its app

The base branch is what worktrees are compared with and merged into, and
what the base branch app runs. The choice stays on this machine.

1. `redpact base` prints `base`, `chosen` (false when Redpact inferred it) and
   `branches`. Name the branch to the user and ask whether it is the one
   their work merges into.
2. Only when they name another: `redpact base <branch>`. It changes what every
   worktree of the repository is compared with. `redpact base --auto` leaves
   the choice to Redpact again.
3. The app runs from the settings committed on the base branch, or from the
   main worktree's when that commit has none, so it can start only once
   `.redpact/settings.json` with `app` and `workspace` is there. When you set up in another branch, tell the user what is missing and
   stop here until it is merged.
4. When the user agrees to start it: `redpact app start`, then `redpact app`
   until `state` is `running` or `failed`
   ([commands.md](commands.md#the-base-branch-app)). For `failed`, tell the
   user `detail`; a fix goes to the base branch as any other change.
5. Give the user its `url`, and say that it keeps running, follows the base
   branch, and is started and stopped under Infrastructure, Services.

## A project

A project is a set of repositories and one list of services that any test in
any of them names with `uses`. A service comes from a Compose file one of the
repositories already has, from an image, from an address Redpact does not
start, or from one of the repositories' apps. No repository has to be an
infrastructure repository.

1. Start from this repository alone. Add others when its tests or app need
   what they define, or the user named them. A repository belongs to at most
   one project.
2. `redpact project scan <dir>...` with a folder of each repository. It
   prints `repos` (the name each repository gets and its root), `candidates`
   (each service a Compose file at a repository's root defines, with a
   `problem` when Redpact cannot use it as it is), a `draft` list with those
   services and an app for each repository whose settings have `app`, and
   `warnings`, such as a test whose `uses` names a service the draft lacks.
   It reads and names each repository's main worktree, so settings you have
   not merged yet are not in the draft.
3. Edit the draft, in the format below, and write it to a file outside
   `.redpact/`, for example `/tmp/redpact-project.json`:
   - Keep the Compose services the tests or the app need; drop the rest. A
     Compose file in a subfolder is named by its path, such as
     `api/infra/compose.yaml`.
   - Have an `app` entry for each repository with an app, with the services
     that app `uses`. The draft names every service of the repository's own
     Compose files; keep those the app connects to.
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
   remote URL, so check first that no URL holds a credential; a repository without one fails with `no_remote`, so ask the
   user to add it. Tell the user to commit `.redpact/stack.json`.
7. Draw the project's architecture and hand it in (below). When the list
   changes later, offer to draw it again.

### Drawing the architecture

People see the project under Infrastructure, Diagram as one picture you draw:
which repositories' tests use which services, which services are apps of
which repository, and which are shared or external. Redpact shows your page
as it is, with the time you handed it in; it does not check what it says,
so draw only what the list and the repositories show.

1. Read the project's list and each member's `.redpact/settings.json` (its
   tests' `uses`). Do not guess services that are in neither.
2. Write one self-contained HTML file outside the repositories, for example
   `/tmp/redpact-architecture.html`:
   - Draw with HTML elements and a `<style>` block, not `<svg>`: boxes are
     elements, names are text, so the page reflows at any width and reads
     aloud. Show each arrow as an element too, such as a list of the
     services a repository uses under its box.
   - No scripts, no external files, fonts or images: the page is shown in a
     sandbox that runs no script and loads nothing from elsewhere. An image
     must be a `data:` URL.
   - At most 1 MiB. Shapes and text, not screenshots.
   - Name repositories and services exactly as the list does. Put the
     repositories whose tests run on one side, the services on the other,
     an arrow from each test repository to each service it uses, and mark
     apps, shared services and external ones apart.
   - It reads as part of the app, light or dark, like a work report. Redpact
     gives the body its background, text colour and font, and reloads the page
     when the reader switches the theme. Leave the page's background to it and
     take every colour from its variables: `--rp-bg`, `--rp-fg`, `--rp-muted`
     for labels, `--rp-line` for borders and arrows, `--rp-soft` for a box or
     group, `--rp-accent` for the one thing that matters most, `--rp-add`,
     `--rp-del`, `--rp-warn` and their `-bg` surfaces, `--rp-sans` and
     `--rp-mono`. For a colour of your own, write
     `light-dark(<light>, <dark>)`. Do not set `color-scheme`.
3. Inside any worktree of one of the project's repositories, run
   `redpact project diagram <file.html>`. It replaces the project's previous
   diagram and prints `project`, `updatedAt` and `link`.
4. Tell the user it is under Infrastructure, Diagram, or give them `link`.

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
  (default `10m`, at least `5m`). A later run restarts them with their data.
- `cache`: absolute paths outside `/workspace` where the build tool keeps
  downloads (`/root/.gradle`, `/root/.m2`, `/root/.npm`), kept between runs.
- `include`: files Git ignores that the tests need. Keep secrets in local
  values (`redpact env set`) instead.
- `docker`: `true` only when the tests start containers themselves, such as
  Testcontainers. It lets the tests control Docker on this computer, so say
  that to the user and propose it only when they agree.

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

A repository with an app that people look at, or that a test needs (its own
or another repository's), describes it in `.redpact/settings.json`:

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
                              "api":  {"secrets": ["LLM_TOKEN"]}}},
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

## Settings format

`.redpact/settings.json` lives at the repository root. It is committed, or
kept out of Git in the main worktree, where every worktree and base branch
commit without the file finds it.
It is written through `redpact setup apply` (above).
Unknown keys are rejected. `redpact schema settings` prints the file's JSON
Schema, every key with its type and default, for this version.

```json
{
  "tests": {
    "unit": {"mode": "in-process", "command": "go test ./..."},
    "lint": {"mode": "in-process", "command": "golangci-lint run ./..."}
  },
  "default": ["unit", "lint"]
}
```

- `tests.<name>`: a check to run. The name is a label. Tests, linters,
  formatters and builds all fit: anything that exits 0 when it passes.
- `mode`: `in-process` (the tests call the code directly) or `out-of-process`
  (Redpact starts the app and the tests reach it from outside).
- `dir`: optional folder the command runs in, relative to the worktree root.
  Useful when one repository holds several projects.
- `command`: shell command run in `dir` (the worktree root by default). Exit
  code 0 means passed and anything else means failed, so write commands that
  exit non-zero on failure: `gofmt -d .` rather than `gofmt -l .`, no
  `|| true`, and no pipe such as `| tee`, which reports only its last command.
- `timeout`: optional, such as `"10m"`; 30 minutes by default.
- `paths`: optional globs of the files the test checks, relative to the
  worktree root (`"web/**"`, `"**/*.go"`). `redpact test` skips the test when
  no changed file matches. Without it the test always runs. A changed file
  that matches no test's `paths` runs every default test. One that matches
  only a test outside `default` does not run it: the answer lists that test in
  `skipped` as `not_default`.
- `changeCommand`: optional command `redpact test` runs instead of `command`
  so the project's tool runs only the cases the changes touch, for example
  `./node_modules/.bin/vitest run --changed $REDPACT_BASE`. It must exit 0 when no case is
  selected. `redpact test --full` always runs `command`.
- `env.passthrough`, `env.set`: optional variables beyond the built-in allow
  list.
- Local values: the user keeps per-machine values such as database URLs and
  API keys with `redpact env set <name>`. Every test of the repository gets
  them, `env.set` wins over them, and their values show as `***` in logs.
  The base branch app and a worktree's app get them too, below what the services export,
  `app.env` and the project entry's `env`. They are not part of the settings file.
- `uses`: optional services the test needs from the project's service list,
  such as `["mysql", "api", "llm=mock"]` (A project, above). `redpact test` starts them before the command, passes their
  addresses as variables, and retains container services for workspace sessions.
- `results`: optional, where the command writes per-case results, so
  failures are named and compared case by case: `{"format": "junit", "path":
  "build/test-results/test/*.xml"}`, `{"format": "go-json"}` for `go test
  -json` output or `{"format": "vitest-json"}` for Vitest's json reporter.
  `path` is a glob relative to `dir`; without it the JSON formats read the
  command's output. Results never change whether a test passed.
- `default`: the tests a run without names covers. Without it, every
  in-process test is a default test.
- `workspace`: new repository setup chooses and saves a container image if
  omitted. Explicit `null` selects host execution. A workspace object runs
  every test in a container instead of on this
  machine: `{"image": "eclipse-temurin:21-jdk", "cache": ["/root/.gradle"]}`.
  By default (`keep: "session"`) the workspace and its container services
  stay up for review. They stop after `idle` (default `10m`) and restart on
  use. `keep: "run"` uses disposable containers. Worktree files sync by diff
  into a volume at `/workspace` that keeps build output between runs, and
  `redpact test --full` recreates the workspace and its container services. `cache` paths are kept in
  volumes the repository's worktrees share. `include` lists files Git
  ignores that the tests still need; `docker: true` lets the tests start
  containers themselves. Commands get only the variables the test lists and
  the local values, never this machine's `PATH`; failures to start or sync
  the container fail the test as `runner_failed`. Running the tests in a
  container, above, explains when to use it.

Every command gets `REDPACT_SCOPE` (`change`, `full` or `named`),
`REDPACT_BASE` (the commit where the branch left the base branch, or empty)
and `REDPACT_CHANGED_FILES` (a file listing the changed paths, one per line).

Newer Redpact versions accept more keys. `redpact schema settings` from the
installed binary lists exactly what it supports.
