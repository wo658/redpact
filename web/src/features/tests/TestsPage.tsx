import { uiCopy } from "../../ui/copy";
import { FlaskConical } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useCheckout, useRun, useRunLog } from "../../api/queries";
import type { Run, TestRun } from "../../api/types";
import { excerpt, failureCards, testBadge, type FailureCard } from "../../model/testRun";
import { LogView } from "../../ui/LogView";
import { SideSplitter, useSideSplit } from "../../ui/split";
import { StateBadge } from "../../ui/StateBadge";
import { StateMessage } from "../../ui/StateMessage";
import { Status } from "../../ui/status";

// TestsPage is a piece of work's Tests tab: the checkout's last run read
// against the base branch, as a list of its tests beside the picked one's
// log. Each new failure sits under its test and opens on its own lines.
// There is no run heading: the tab shows a run's progress and its new
// failures, and the rows say the rest.
export function TestsPage({ checkoutId, runId }: { runId?: string; checkoutId: string }) {
  const checkout = useCheckout(checkoutId);
  const run = useRun(runId ?? checkout.data?.lastRunId);
  const c = checkout.data;
  if (!c || ((runId || c.lastRunId) && !run.data)) {
    return <Status loading={checkout.loading || run.loading} error={checkout.error ?? run.error} />;
  }
  const sessions = c.explorations?.map((s) => (
    <details className="card" key={s.started}>
      <summary>
        {s.title} · {s.result} · {s.requests.length} requests
      </summary>
      <p>
        {s.started} · {s.commit.slice(0, 7)}
      </p>
      {s.requests.map((req, i) => (
        <details key={i}>
          <summary>
            {req.method} {req.path} · {req.status} · {req.durationMs} ms
          </summary>
          {req.request && <pre>{req.request}</pre>}
          <pre>{req.error || req.response}</pre>
        </details>
      ))}
      {s.note && <p>{s.note}</p>}
    </details>
  ));
  if (!run.data) {
    return (
      <>
        {sessions}
        <section className="card">
          <StateMessage
            icon={FlaskConical}
            title={uiCopy.testsPage.noTestRunYet}
            description={uiCopy.testsPage.theTestsRunWhenTheAgentRuns}
          />
        </section>
      </>
    );
  }
  const r = run.data;
  const base = r.base?.branch ?? c.base ?? "";
  return (
    <>
      {sessions}
      <RunView key={r.id} run={r} base={base} />
    </>
  );
}

// firstPick is what the tab opens on: the first new failure, else the
// running test, else the first test that did not pass, else the first test.
function firstPick(run: Run, cards: FailureCard[]): string | undefined {
  const t =
    run.tests.find((x) => x.status === "running") ??
    run.tests.find((x) => x.status === "finished" && x.result !== "passed") ??
    run.tests.find((x) => x.status !== "queued");
  return cards[0]?.key ?? t?.name;
}

// RunView is one run: its tests, each new failure under its test, beside
// the picked test's log.
function RunView({ run, base }: { run: Run; base: string }) {
  const active = run.status === "running" || run.status === "queued";
  const cards = active ? [] : failureCards(run);
  const [picked, setPicked] = useState<string>();
  const side = useSideSplit({ name: "tests", initial: 360, min: 240, mainMin: 360, side: "left" });
  const known = (key: string | undefined) =>
    key !== undefined && (cards.some((k) => k.key === key) || run.tests.some((t) => t.name === key));
  const current = known(picked) ? picked : firstPick(run, cards);
  const card = cards.find((k) => k.key === current);
  const test = run.tests.find((t) => t.name === (card?.test ?? current));

  return (
    <div className="card tests" style={side.style}>
      <section className="tests-side" aria-label="Tests in this run" data-list="main">
        <ul className="tests-list">
          {run.tests.map((t) => (
            <li key={t.name}>
              <TestRow t={t} base={base} on={current === t.name} onPick={() => setPicked(t.name)} />
              {cards.some((k) => k.test === t.name) && (
                <ul className="tests-list test-cases" aria-label={`${t.name} failures`}>
                  {cards
                    .filter((k) => k.test === t.name)
                    .map((k) => (
                      <li key={k.key}>
                        <CaseRow card={k} on={current === k.key} onPick={() => setPicked(k.key)} />
                      </li>
                    ))}
                </ul>
              )}
            </li>
          ))}
        </ul>
      </section>
      <SideSplitter label="Resize test list" {...side} />
      {test ? <TestLog runId={run.id} test={test} card={card} /> : <div className="tests-log" />}
    </div>
  );
}

function TestRow({ t, base, on, onPick }: { t: TestRun; base: string; on: boolean; onPick: () => void }) {
  const badge = testBadge(t, base);
  // Why a command did not finish, as plain text: the run proves nothing,
  // but nothing is wrong with the work.
  const why = t.result === "runner_failed" ? t.detail : undefined;
  return (
    <button
      type="button"
      className={on ? "list-row test-pick is-on" : "list-row test-pick"}
      aria-pressed={on}
      aria-label={`${t.name}, ${badge.label}`}
      disabled={t.status === "queued"}
      onClick={onPick}
    >
      <span className="test-text">
        <span className="mono t-strong">{t.name}</span>
        {why && <span className="t-meta">{why}</span>}
      </span>
      <StateBadge {...badge} />
    </button>
  );
}

// CaseRow is one new failure under its test: the case, its class or file
// and the first line of its message, the one thing in the list that is red.
function CaseRow({ card, on, onPick }: { card: FailureCard; on: boolean; onPick: () => void }) {
  const message = card.message?.split("\n").find((l) => l.trim() !== "");
  return (
    <button
      type="button"
      className={on ? "list-row test-pick is-case is-on" : "list-row test-pick is-case"}
      aria-pressed={on}
      aria-label={`${card.name}, ${card.group}`}
      onClick={onPick}
    >
      <span className="test-text">
        <span className="mono">{card.name}</span>
        <span className="t-meta">{card.group}</span>
        {message && <span className="t-meta tone-fail mono">{message.trim()}</span>}
      </span>
    </button>
  );
}

const splitLines = (text: string | undefined) => (text ? text.replace(/\n$/, "").split("\n") : []);

// TestLog is the picked test's whole log. A picked case marks its lines and
// scrolls to them; a running test's log follows its end.
function TestLog({ runId, test, card }: { runId: string; test: TestRun; card?: FailureCard }) {
  const { data, error } = useRunLog(runId, test.name);
  const box = useRef<HTMLDivElement>(null);
  const lines = splitLines(data);
  const marked = card ? excerpt(lines, card).marked : undefined;
  const running = test.status === "running";
  // A log that grows scrolls again.
  const length = lines.length;
  useEffect(() => {
    const el = box.current;
    if (!el || length === 0) {
      return;
    }
    const mark = el.querySelector("[role=group]");
    if (mark) {
      mark.scrollIntoView?.({ block: "center" });
      return;
    }
    el.scrollTop = running || !card ? el.scrollHeight : 0;
  }, [length, card, running]);

  if (data === undefined && !error) {
    return (
      <div className="tests-log">
        <Status loading />
      </div>
    );
  }
  return (
    <div className="tests-log" ref={box}>
      <LogView
        label={`${test.name} log`}
        lines={error ? [`Could not load the log: ${error}`] : lines}
        marked={marked}
        markLabel="Failing assertion"
      />
    </div>
  );
}
