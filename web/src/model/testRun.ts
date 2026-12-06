import type { Run, TestCase, TestRun } from "../api/types";
import type { StateTone } from "./inbox";

// What the Tests tab says about a run: its failures next to the base branch
// (decision 0013), refined by the failed cases a test's results name (0020).
// The exit code decides a test; cases only point at the lines to read.

// ago says how long ago a time was, in the largest whole unit.
export function ago(iso: string, now: number): string {
  const min = Math.floor((now - Date.parse(iso)) / 60_000);
  if (min < 1) {
    return "just now";
  }
  if (min < 60) {
    return `${min}m ago`;
  }
  const h = Math.floor(min / 60);
  return h < 48 ? `${h}h ago` : `${Math.floor(h / 24)}d ago`;
}

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

// FailureCard is one new failure: a failed case, or the whole test when its
// cases are unknown. group is the case's suite (its class or file), or the
// command a test without cases ran.
export interface FailureCard {
  key: string;
  test: string;
  name: string;
  group: string;
  // The case's index in the test's cases, which the log API takes.
  caseIndex?: number;
  log?: TestCase["log"];
  message?: string;
}

// failureCards lists a run's new failures. Of a test that fails only here,
// the cases the base passes or lacks; when its cases were not compared,
// every failed case.
export function failureCards(run: Run): FailureCard[] {
  return run.tests.flatMap((t): FailureCard[] => {
    if (t.result !== "failed" || t.state !== "new_failure") {
      return [];
    }
    const cases = (t.cases ?? []).map((c, i) => ({ c, i })).filter(({ c }) => c.status === "failed");
    if (cases.length === 0) {
      return [{ key: t.name, test: t.name, name: t.name, group: t.command }];
    }
    const compared = cases.some(({ c }) => c.state !== undefined);
    return cases
      .filter(({ c }) => !compared || c.state === "new_failure")
      .map(({ c, i }) => ({
        key: `${t.name}#${i}`,
        test: t.name,
        name: c.name,
        group: c.suite || t.name,
        caseIndex: i,
        log: c.log,
        message: c.message,
      }));
  });
}

// newFailureCount counts new failures as cases where they were compared,
// else as the cards that stand for them.
function newFailureCount(run: Run, cards: FailureCard[]): number {
  return run.tests.reduce((n, t) => {
    if (t.result !== "failed" || t.state !== "new_failure") {
      return n;
    }
    return n + (t.newFailures ?? cards.filter((c) => c.test === t.name).length);
  }, 0);
}

export interface RunHeading {
  title: string;
  // The commit the run tested, short; the screen sets it in code type.
  sha: string;
  meta: string[];
}

// runHeading is the line over a run and the facts under it. uncommitted is
// the worktree's uncommitted work now; it is named when it is newer than the
// run, since the run could not have tested it.
export function runHeading(run: Run, base: string, uncommitted: { files: number; at: string } | null): RunHeading {
  const sha = run.source?.start?.commit.slice(0, 7) ?? "";
  if (run.status === "running" || run.status === "queued") {
    return { title: "Run on", sha, meta: [run.status === "queued" ? "Queued" : "Running"] };
  }
  const broken = run.tests.filter((t) => t.result === "runner_failed");
  if (broken.length > 0) {
    return { title: `${broken.map((t) => t.name).join(" and ")} could not run`, sha, meta: [...run.verdict.reasons] };
  }

  const finished = run.tests.filter((t) => t.status === "finished");
  const passed = finished.reduce((n, t) => n + (t.caseCounts ? t.caseCounts.passed : t.result === "passed" ? 1 : 0), 0);
  const onBase = finished.reduce((n, t) => n + (t.baseFailures ?? (t.result === "failed" && t.state === "broken_on_base" ? 1 : 0)), 0);
  const meta: string[] = [];
  if (passed > 0) {
    meta.push(`${passed} passed`);
  }
  if (onBase > 0) {
    meta.push(`${onBase} also ${onBase === 1 ? "fails" : "fail"} on ${base}`);
  }
  if (uncommitted && Date.parse(uncommitted.at) > Date.parse(run.finishedAt ?? run.startedAt)) {
    meta.push(`${plural(uncommitted.files, "uncommitted file")}, not in this run`);
  }

  const cards = failureCards(run);
  if (cards.length > 0) {
    return { title: `${plural(newFailureCount(run, cards), "new failure")} vs ${base}`, sha, meta };
  }
  if (run.result === "passed") {
    return { title: `All ${plural(finished.length, "test")} passed`, sha, meta: [] };
  }
  return { title: `No new failures vs ${base}`, sha, meta };
}

// testBadge names where one test stands, in the inbox's tones.
export function testBadge(t: TestRun, base: string): { label: string; tone: StateTone } {
  if (t.status === "running") {
    return { label: "Running", tone: "run" };
  }
  if (t.status !== "finished") {
    return { label: t.status === "queued" ? "Queued" : "Canceled", tone: "idle" };
  }
  if (t.result === "runner_failed") {
    return { label: "Did not finish", tone: "fail" };
  }
  if (t.result === "passed") {
    return { label: "Passed", tone: "pass" };
  }
  switch (t.state) {
    case "new_failure":
      return { label: "New failure", tone: "fail" };
    case "broken_on_base":
      return { label: `Fails on ${base} too`, tone: "warn" };
    case "flaky":
      return { label: "Flaky", tone: "warn" };
    default:
      return { label: `Exit ${t.exitCode}`, tone: "fail" };
  }
}

// At most this many lines of a log stand in a card.
const excerptLines = 12;

export interface Excerpt {
  first: number;
  lines: string[];
  marked?: { from: number; to: number };
}

// excerpt picks the lines of a log to show for a failure: the start of the
// case's own lines with its message marked, or the end of the log when the
// failure has no case.
export function excerpt(log: string[], c: Partial<Pick<TestCase, "log" | "message">>): Excerpt {
  if (!c.log) {
    const first = Math.max(1, log.length - excerptLines + 1);
    return { first, lines: log.slice(first - 1) };
  }
  const first = c.log.from;
  const lines = log.slice(first - 1, Math.min(c.log.to, first - 1 + excerptLines));
  const message = (c.message ?? "").split("\n").filter((l) => l.trim() !== "");
  const at = message.length > 0 ? lines.findIndex((l) => l.includes(message[0].trim())) : -1;
  if (at < 0) {
    return { first, lines };
  }
  const to = Math.min(first + at + message.length - 1, first + lines.length - 1);
  return { first, lines, marked: { from: first + at, to } };
}
