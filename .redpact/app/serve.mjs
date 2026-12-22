// Runs the Redpact built from this worktree as the repository's app, with a
// data folder and a sample repository of its own.
//
// The runtime listens on the loopback address and answers only requests
// addressed to it, which a container's published port cannot reach. This
// proxy listens where Redpact asks and readdresses each request. It belongs
// to this container, so the runtime itself keeps both protections.
import { execFileSync, spawn } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import http from "node:http";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

const redpact = resolve("bin/redpact");
const dir = mkdtempSync(join(tmpdir(), "redpact-app-"));
const home = join(dir, "home");
const sample = join(dir, "sample");
const env = {
  ...process.env,
  REDPACT_HOME: home,
  GIT_AUTHOR_NAME: "Sample",
  GIT_AUTHOR_EMAIL: "sample@example.com",
  GIT_COMMITTER_NAME: "Sample",
  GIT_COMMITTER_EMAIL: "sample@example.com",
};
// Cookies ignore the port of an address but the runtime names its own after
// it, so a port of its own keeps two apps, and the person's Redpact, apart.
const port = 30000 + Math.floor(Math.random() * 20000);
mkdirSync(home);
writeFileSync(join(home, "config.json"), JSON.stringify({ runtime: { port } }));

const runtime = spawn(redpact, ["serve"], { env, stdio: "inherit" });
runtime.on("exit", (code) => process.exit(code ?? 1));
for (const signal of ["SIGINT", "SIGTERM"]) {
  process.on(signal, () => runtime.kill(signal));
}
while (!existsSync(join(home, "runtime.json"))) {
  await sleep(100);
}
seed();

const { addr } = JSON.parse(readFileSync(join(home, "runtime.json"), "utf8"));
http
  .createServer((req, res) => {
    const headers = { ...req.headers, host: addr };
    if (headers.origin === "http://" + req.headers.host) {
      headers.origin = "http://" + addr;
    }
    const [hostname, target] = addr.split(":");
    const upstream = http.request({ hostname, port: target, method: req.method, path: req.url, headers }, (answer) => {
      res.writeHead(answer.statusCode, answer.headers);
      answer.pipe(res);
    });
    upstream.on("error", () => res.destroy());
    res.on("close", () => upstream.destroy());
    req.pipe(upstream);
  })
  .listen(Number(process.env.PORT), process.env.HOST);

// seed makes a repository with one branch to review and one that fails.
function seed() {
  const run = (cwd, program, ...args) => execFileSync(program, args, { cwd, env, stdio: ["ignore", "ignore", "inherit"] });
  const write = (root, files) => Object.entries(files).forEach(([name, text]) => writeFileSync(join(root, name), text));
  mkdirSync(join(sample, ".redpact"), { recursive: true });
  run(sample, "git", "init", "-q", "-b", "main");
  write(sample, {
    ".redpact/settings.json": JSON.stringify({ workspace: null, tests: { greets: { mode: "in-process", command: "sh greet.sh | grep -q Hello" } } }),
    "greet.sh": "echo Hello\n",
  });
  run(sample, "git", "add", ".");
  run(sample, "git", "commit", "-q", "-m", "feat: greet");
  const branches = [
    { name: "greet-by-name", subject: "feat: greet people by name", text: 'echo "Hello, ${1:-you}"\n', passes: true },
    { name: "shorten-greeting", subject: "feat: shorten the greeting", text: "echo Hi\n", passes: false },
  ];
  for (const { name, subject, text, passes } of branches) {
    const root = join(dir, name);
    run(sample, "git", "worktree", "add", "-q", "-b", name, root);
    write(root, { "greet.sh": text });
    run(root, "git", "commit", "-q", "-am", subject);
    try {
      run(root, redpact, "test", "--full");
    } catch (error) {
      // A failed verdict exits with an error, as this branch should.
      if (passes) {
        throw error;
      }
    }
    if (passes) {
      writeFileSync(join(dir, name + ".html"), "<p>The greeting takes a name, and still works without one.</p>");
      run(root, redpact, "result", "--summary-file", join(dir, name + ".html"));
    }
  }
}
