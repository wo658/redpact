import { uiCopy } from "../../ui/copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { ChevronDown, ChevronRight, Copy, FlaskConical, Terminal } from "lucide-react";
import { Fragment, useState } from "react";
import { useCheckout, useInbox, useRun, useRunLog } from "../../api/queries";
import type { Run } from "../../api/types";
import { excerpt, failureCards, runHeading, testBadge, type FailureCard } from "../../model/testRun";
import { copyText } from "../../ui/clipboard";
import { LogView } from "../../ui/LogView";
import { StateBadge } from "../../ui/StateBadge";
import { StateMessage } from "../../ui/StateMessage";
import { Status } from "../../ui/status";

// A whole log scrolls inside its card rather than stretching the page.
const fullLogStyle = { maxHeight: 480 };

// TestsPage is a piece of work's Tests tab: the checkout's last run read
// against the base branch. New failures come first, one card
// each with the lines that say why; otherwise every test of the run, with
// its progress while it runs and why it did not finish when it broke.
export function TestsPage({ checkoutId, projectId, runId }: { runId?: string; checkoutId: string; projectId: string | undefined }) {
  const checkout = useCheckout(checkoutId);
  const run = useRun(runId ?? checkout.data?.lastRunId);
  const { data: inbox } = useInbox(projectId);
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
  const row = inbox?.rows.find((x) => x.checkoutId === checkoutId);
  const head = runHeading(r, base, row?.uncommitted ?? null);
  const active = r.status === "running" || r.status === "queued";
  const cards = active ? [] : failureCards(r);
  const sha = <code>{head.sha}</code>;

  return (
    <>
      {sessions}
      <div className="stack">
        {active ? (
          <>
            <h2 className="t-section">
              {head.title} {sha}
            </h2>
            <span className="t-meta">{head.meta.join(" · ")}</span>
          </>
        ) : (
          <>
            <h2 className="t-section">{head.title}</h2>
            <span className="t-meta">
              {sha}
              {head.meta.length > 0 && " · "}
              {head.meta.join(" · ")}
            </span>
          </>
        )}
      </div>
      {cards.length > 0 ? (
        <div className="failure-list">
          {cards.map((card, index) => (
            <FailureCardView key={card.key} runId={r.id} card={card} initiallyOpen={index === 0} />
          ))}
        </div>
      ) : (
        <TestList run={r} base={base} />
      )}
    </>
  );
}

const splitLines = (text: string | undefined) => (text ? text.replace(/\n$/, "").split("\n") : []);

// FailureCardView is one new failure: its name and class or file, and the
// lines of the log about it with the failing assertion marked.
function FailureCardView({ runId, card, initiallyOpen }: { runId: string; card: FailureCard; initiallyOpen: boolean }) {
  const [open, setOpen] = useState(initiallyOpen);
  const titleId = `failure-${card.key}`;
  return (
    <section aria-labelledby={titleId}>
      <div className="list-row test-row">
        <div className="test-name">
          <h3 className="mono t-body t-strong" id={titleId}>
            {card.name}
          </h3>
          <span className="t-meta">{card.group}</span>
        </div>
        <StateBadge label="Failed" tone="fail" />
        <Button
          color="secondary"
          variant="ghost"
          size="sm"
          uniform
          aria-label={`${card.name} details`}
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {open ? <ChevronDown className="icon" /> : <ChevronRight className="icon" />}
        </Button>
      </div>
      {open && <FailureDetails runId={runId} card={card} />}
    </section>
  );
}

function FailureDetails({ runId, card }: { runId: string; card: FailureCard }) {
  const { data, error } = useRunLog(runId, card.test);
  const [full, setFull] = useState(false);
  const [copied, setCopied] = useState(false);
  const lines = splitLines(data);
  const part = excerpt(lines, card);
  const copy = () => {
    copyText(part.lines.join("\n")).then(
      () => {
        setCopied(true);
        setTimeout(() => setCopied(false), 1500);
      },
      () => undefined,
    );
  };

  return (
    <div className="failure-details">
      <div className="row" style={{ flex: "none" }}>
        <Button
          color="secondary"
          variant="ghost"
          size="sm"
          pill
          aria-label={`Copy ${card.name} log excerpt`}
          disabled={!data}
          onClick={copy}
        >
          <Copy className="icon" aria-hidden="true" />
          {copied ? "Copied" : "Copy"}
        </Button>
        <Button color="secondary" variant="ghost" size="sm" pill aria-expanded={full} onClick={() => setFull(!full)}>
          <Terminal className="icon" aria-hidden="true" />
          Full log
        </Button>
      </div>
      {error ? (
        <StateMessage kind="error" title={`No log: ${error}`} heading={3} />
      ) : data === undefined ? (
        <Status loading />
      ) : full ? (
        <div style={{ ...fullLogStyle, overflow: "auto", borderRadius: "0 0 var(--r-lg) var(--r-lg)" }}>
          <LogView label={`${card.test} full log`} lines={lines} marked={part.marked} markLabel="Failing assertion" />
        </div>
      ) : (
        <LogView
          label={`${card.name} log excerpt`}
          lines={part.lines}
          first={part.first}
          marked={part.marked}
          markLabel="Failing assertion"
        />
      )}
    </div>
  );
}

// TestList is every test of a run in one card: where each stands, its log
// on request, the running test's log as it grows, and why a test did not
// finish.
function TestList({ run, base }: { run: Run; base: string }) {
  const [open, setOpen] = useState<Set<string>>(() => new Set(run.tests.filter((t) => t.status === "running").map((t) => t.name)));
  const toggle = (name: string) => {
    const next = new Set(open);
    if (!next.delete(name)) {
      next.add(name);
    }
    setOpen(next);
  };
  return (
    <section className="card list" aria-label="Tests in this run" data-list="main">
      {run.tests.map((t) => (
        <Fragment key={t.name}>
          <div className="list-row test-row">
            <h3 className="mono t-body t-strong">{t.name}</h3>
            <StateBadge {...testBadge(t, base)} />
            <Button
              color="secondary"
              variant="ghost"
              size="sm"
              pill
              aria-label={`Open the ${t.name} test log`}
              aria-expanded={open.has(t.name)}
              disabled={t.status === "queued"}
              onClick={() => toggle(t.name)}
            >
              <Terminal className="icon" aria-hidden="true" />
              Log
            </Button>
          </div>
          {t.result === "runner_failed" && t.detail && (
            <div className="list-row stack is-stretch">
              <h4 className="t-body t-strong tone-fail">The command did not finish</h4>
              <p className="mono" style={{ overflowWrap: "anywhere" }}>
                {t.detail}
              </p>
            </div>
          )}
          {open.has(t.name) && <TestLog runId={run.id} test={t.name} running={t.status === "running"} />}
        </Fragment>
      ))}
    </section>
  );
}

// TestLog is one test's log under its row: while it runs, its latest lines.
function TestLog({ runId, test, running }: { runId: string; test: string; running: boolean }) {
  const { data, error } = useRunLog(runId, test);
  if (error) {
    return <StateMessage kind="error" title={`No log: ${error}`} heading={3} />;
  }
  if (data === undefined) {
    return <Status loading />;
  }
  const lines = splitLines(data);
  if (running) {
    const tail = excerpt(lines, {});
    return <LogView label={`${test} log so far`} lines={tail.lines} first={tail.first} />;
  }
  return (
    <div style={{ ...fullLogStyle, overflow: "auto" }}>
      <LogView label={`${test} log`} lines={lines} />
    </div>
  );
}
