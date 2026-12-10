import { uiCopy } from "../../ui/copy";
import { Toast } from "../../ui/Toast";
import { Badge } from "@openai/apps-sdk-ui/components/Badge";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Checkbox } from "@openai/apps-sdk-ui/components/Checkbox";
import { LoadingIndicator } from "@openai/apps-sdk-ui/components/Indicator";
import { Textarea } from "@openai/apps-sdk-ui/components/Textarea";
import { ArrowUp, CircleCheck, CircleX, FolderGit2, Plus, Square } from "lucide-react";
import { useCallback, useEffect, useId, useState } from "react";
import { useSWRConfig } from "swr";
import { useClient } from "../../api/context";
import { useAgentOutput, useAgents, useCheckouts, useReposTests } from "../../api/queries";
import type { AgentItem, AgentRecord, Checkout, Repo, RepoTests, SetupCheck } from "../../api/types";
import { askRefusal, conversations, endText, working } from "../../model/agents";
import { routeHref } from "../../model/route";
import { type AnswerPart, checkReport, questionText, setupCheckout, setupRefusal, splitAnswer } from "../../model/setup";
import { copyText } from "../../ui/clipboard";
import { LogView } from "../../ui/LogView";
import { PageHeader } from "../../ui/PageHeader";
import { StateMessage } from "../../ui/StateMessage";
import { RedpactMark } from "../../ui/RedpactMark";
import { Status } from "../../ui/status";

// SetupPage gets a project's repositories ready for Redpact:
// the repositories and whether each has settings, beside a conversation with
// an agent that reads one of them and proposes settings. The agent changes
// nothing; the person checks a proposal, which runs each test once, and
// applies it.
export function SetupPage({ repos, checkoutId }: { repos: Repo[]; checkoutId?: string }) {
  const checkouts = useCheckouts();
  const tests = useReposTests(repos.map((r) => r.id));
  const rows = repos.map((repo, i) => ({ repo, tests: tests.data?.[i], checkout: setupCheckout(repo, checkouts.data ?? []) }));
  // Without a worktree in the URL the page opens the first repository still
  // without settings, and stays on it once its settings are written.
  const [opened, setOpened] = useState<string>();
  const first = rows.find((r) => r.checkout && r.tests && !r.tests.found) ?? (tests.data ? rows.find((r) => r.checkout) : undefined);
  const shownId = checkoutId ?? opened ?? first?.checkout?.id;
  const picked = shownId ? (rows.find((r) => r.checkout?.id === shownId) ?? pickedBy(rows, checkouts.data, shownId)) : undefined;

  // Not page-wide: a conversation shows nothing more on a wider line, so it
  // stays in the centred column every page shares.
  return (
    <div className="page compact-page page-fill">
      <PageHeader title={picked ? `Set up / ${picked.repo.name}` : "Set up"}>
        {picked?.checkout && <span className="t-meta mono">{picked.checkout.branch} · claude</span>}
      </PageHeader>
      <div className="setup">
        <RepoList rows={rows} current={picked?.checkout?.id} loading={checkouts.loading || tests.loading} />
        {picked?.checkout ? (
          <SetupChat
            key={picked.checkout.id}
            repo={picked.repo}
            checkout={picked.checkout}
            hasSettings={picked.tests?.found ?? false}
            onApplied={setOpened}
          />
        ) : (
          <section className="card">
            <Status loading={checkouts.loading} error={checkouts.error} />
            {!checkouts.loading && (
              <StateMessage icon={FolderGit2} title={uiCopy.setupPage.noWorktree} description={uiCopy.setupPage.connectInstructions} />
            )}
          </section>
        )}
      </div>
    </div>
  );
}

type Row = { repo: Repo; tests?: RepoTests; checkout?: Checkout };

// pickedBy finds the repository of a worktree that is not the one the page
// would pick for it, such as a task branch's.
function pickedBy(rows: Row[], checkouts: Checkout[] | undefined, id: string): Row | undefined {
  const c = checkouts?.find((x) => x.id === id);
  const row = c && rows.find((r) => r.repo.id === c.repoId);
  return row && { ...row, checkout: c };
}

function RepoList({ rows, current, loading }: { rows: Row[]; current?: string; loading: boolean }) {
  const titleId = useId();
  return (
    <section className="card setup-repos" aria-labelledby={titleId}>
      <div className="card-head">
        <h2 className="t-section" id={titleId}>
          Repositories
        </h2>
      </div>
      <div className="list" data-list="main">
        {rows.length === 0 && <Status loading={loading} />}
        {rows.map(({ repo, tests, checkout }) => {
          const body = (
            <>
              <span className="setup-repo-line">
                <span className="t-strong ell">{repo.name}</span>
                <SettingsWord tests={tests} />
              </span>
              <span className="t-meta mono ell">{checkout ? checkout.branch : "No worktree yet"}</span>
            </>
          );
          if (!checkout) {
            return (
              <div key={repo.id} className="list-row wt-row is-muted">
                {body}
              </div>
            );
          }
          const on = checkout.id === current;
          return (
            <a
              key={repo.id}
              className={`list-row wt-row${on ? " is-on" : ""}`}
              href={routeHref({ page: "setup", checkout: checkout.id })}
              aria-current={on ? "true" : undefined}
            >
              {body}
            </a>
          );
        })}
      </div>
    </section>
  );
}

function SettingsWord({ tests }: { tests?: RepoTests }) {
  if (!tests) {
    return null;
  }
  if (!tests.found) {
    return <span className="t-meta tone-warn">No settings</span>;
  }
  if (!tests.valid) {
    return <span className="t-meta tone-idle">Settings invalid</span>;
  }
  return <span className="t-meta tone-pass">Has settings</span>;
}

// SetupChat is one conversation with the setup agent about one worktree.
function SetupChat({
  repo,
  checkout,
  hasSettings,
  onApplied,
}: {
  repo: Repo;
  checkout: Checkout;
  hasSettings: boolean;
  // Called with the worktree once settings are written there.
  onApplied: (checkoutId: string) => void;
}) {
  const client = useClient();
  const agents = useAgents(checkout.id);

  const [question, setQuestion] = useState("");
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<string>();
  // The conversation shown: undefined follows the newest, null is a new one.
  const [picked, setPicked] = useState<string | null>();
  // How many proposals each answer holds, so they are numbered in order.
  const [counts, setCounts] = useState<Record<string, number>>({});

  const records = agents.data ?? [];
  const all = conversations(records, "setup");
  const shown = picked === null ? undefined : (all.find((c) => c.session === picked) ?? all[0]);
  const running = working(records);
  const starters = [
    `Set ${repo.name} up so its tests run under Redpact`,
    uiCopy.setupPage.explainSettings,
    uiCopy.setupPage.explainFailure,
  ];

  const onCount = useCallback((id: string, n: number) => setCounts((c) => (c[id] === n ? c : { ...c, [id]: n })), []);
  const turns = shown?.turns ?? [];
  // A turn's first proposal follows every proposal of the turns before it.
  const firsts = turns.map((_, i) => 1 + turns.slice(0, i).reduce((sum, t) => sum + (counts[t.id] ?? 0), 0));

  const act = (call: Promise<unknown>, done?: () => void) => {
    setBusy(true);
    setRefusal(undefined);
    call.then(
      () => {
        setBusy(false);
        done?.();
        agents.refresh();
      },
      (e: Error) => {
        setBusy(false);
        setRefusal(askRefusal(e.message));
        agents.refresh();
      },
    );
  };
  const send = (message: string) => {
    const text = message.trim();
    if (text === "" || busy || running) {
      return;
    }
    act(
      client.askSetup(checkout.id, text, shown?.session).then((r) => setPicked(r.session ?? undefined)),
      () => setQuestion(""),
    );
  };
  const canSend = !busy && !running;

  return (
    <section className="card ask" aria-label={repo.name}>
      <div className="card-head has-tools">
        <span className="ask-head-tools">
          {all.length > 1 && (
            <select aria-label="Conversation" value={shown?.session ?? ""} onChange={(e) => setPicked(e.target.value)}>
              {picked === null && <option value="">New conversation</option>}
              {all.map((c) => (
                <option key={c.session} value={c.session}>
                  {c.turns[0].message}
                </option>
              ))}
            </select>
          )}
          {running && (
            <Button color="secondary" variant="ghost" size="sm" pill disabled={busy} onClick={() => act(client.stopAgent(running.id))}>
              <Square className="icon" aria-hidden="true" />
              {running.role === "setup" ? "Stop" : `Stop the ${running.role} agent`}
            </Button>
          )}
          <Button
            color="secondary"
            variant="ghost"
            size="sm"
            pill
            uniform
            aria-label="New conversation"
            disabled={busy || shown === undefined}
            onClick={() => setPicked(null)}
          >
            <Plus className="icon" aria-hidden="true" />
          </Button>
        </span>
      </div>
      <div className="ask-list">
        <Status loading={agents.loading} error={agents.error} />
        {!shown && !agents.loading && (
          <div className="setup-start">
            <p className="t-meta">{uiCopy.setupPage.conversationIntro(repo.name)}</p>
            <div className="setup-starters">
              {starters.map((s) => (
                <Button key={s} color="secondary" variant="outline" size="sm" pill onClick={() => setQuestion(s)}>
                  {s}
                </Button>
              ))}
            </div>
          </div>
        )}
        {shown?.turns.map((t, i) => (
          <Turn
            key={t.id}
            record={t}
            first={firsts[i]}
            checkout={checkout}
            repo={repo}
            hasSettings={hasSettings}
            onCount={onCount}
            onApplied={onApplied}
            onSend={canSend ? send : undefined}
          />
        ))}
        {refusal && (
          <p role="alert" className="tone-idle">
            {refusal}
          </p>
        )}
      </div>
      <form
        className="ask-compose"
        aria-label="Ask the setup agent"
        onSubmit={(e) => {
          e.preventDefault();
          send(question);
        }}
      >
        <Textarea
          rows={2}
          aria-label="Message"
          value={question}
          placeholder={shown ? "Ask a follow-up" : `Ask about setting ${repo.name} up`}
          onChange={(e) => setQuestion(e.target.value)}
          onKeyDown={(e) => {
            // Enter sends; Shift+Enter starts a new line.
            if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
              e.preventDefault();
              send(question);
            }
          }}
        />
        <Button
          type="submit"
          color="secondary"
          variant="soft"
          size="sm"
          pill
          uniform
          aria-label="Send"
          disabled={!canSend || question.trim() === ""}
        >
          <ArrowUp className="icon" aria-hidden="true" />
        </Button>
      </form>
    </section>
  );
}

// Turn is one question, what the agent read, and its answer with the
// proposals in it.
function Turn({
  record,
  first,
  checkout,
  repo,
  hasSettings,
  onCount,
  onApplied,
  onSend,
}: {
  record: AgentRecord;
  // The number of the turn's first proposal.
  first: number;
  checkout: Checkout;
  repo: Repo;
  hasSettings: boolean;
  onCount: (id: string, n: number) => void;
  onApplied: (checkoutId: string) => void;
  onSend?: (text: string) => void;
}) {
  const output = useAgentOutput(record.id);
  const items = output.data ?? [];
  const ended = endText(record);
  const tools = items.filter((i) => i.kind === "tool");
  const said = items.filter((i) => i.kind !== "tool");
  const parts: (AnswerPart | { kind: "error"; text: string })[] = said.flatMap((item): (AnswerPart | { kind: "error"; text: string })[] =>
    item.kind === "text" ? splitAnswer(item.text ?? "") : [{ kind: "error" as const, text: item.text ?? "" }],
  );
  const count = parts.filter((p) => p.kind === "settings").length;
  const loaded = output.data !== undefined;
  useEffect(() => {
    if (loaded) {
      onCount(record.id, count);
    }
  }, [loaded, count, record.id, onCount]);
  return (
    <>
      <p className="ask-q setup-q">{questionText(record.message ?? "")}</p>
      <article className="ask-a" aria-label="Answer">
        <RedpactMark className="ask-avatar" />
        {tools.length > 0 && (
          <ul className="ask-tools t-meta mono" aria-label="What the agent read">
            {tools.map((t, i) => (
              <ToolLine key={i} item={t} />
            ))}
          </ul>
        )}
        {parts.map((p, i) => {
          if (p.kind === "settings") {
            const at = first + parts.slice(0, i).filter((q) => q.kind === "settings").length;
            return (
              <Proposal
                key={i}
                number={at}
                settings={p.text}
                checkout={checkout}
                repo={repo}
                hasSettings={hasSettings}
                onApplied={onApplied}
                onSend={onSend}
              />
            );
          }
          const text = p.text.trim();
          if (text === "") {
            return null;
          }
          return (
            <p key={i} className={p.kind === "text" ? "ask-text" : "ask-text mono tone-idle"}>
              {text}
            </p>
          );
        })}
        {record.state === "running" && <p className="t-meta">Answering…</p>}
        {output.error && <Status loading={false} error={output.error} />}
        {ended && <p className="tone-idle">{ended}</p>}
      </article>
    </>
  );
}

function ToolLine({ item }: { item: AgentItem }) {
  const verb = item.tool === "Bash" ? "Ran" : item.tool;
  return (
    <li className="file-label" title={item.text}>
      <span>{verb}</span>
      {item.text && <span className="ell">{item.text}</span>}
    </li>
  );
}

// A check of proposed settings blocks no merge, so its result is grey.
const CHECK_BADGE = {
  passed: { label: "Passed", color: "secondary" },
  failing: { label: "Failing", color: "secondary" },
  broken: { label: "Cannot run", color: "secondary" },
} as const satisfies Record<SetupCheck["state"], { label: string; color: string }>;

// Proposal is settings the agent proposed, with Redpact's check and apply.
function Proposal({
  number,
  settings,
  checkout,
  repo,
  hasSettings,
  onApplied,
  onSend,
}: {
  number: number;
  settings: string;
  checkout: Checkout;
  repo: Repo;
  hasSettings: boolean;
  onApplied: (checkoutId: string) => void;
  onSend?: (text: string) => void;
}) {
  const client = useClient();
  const { mutate } = useSWRConfig();
  const [checking, setChecking] = useState(false);
  const [result, setResult] = useState<SetupCheck>();
  const [shown, setShown] = useState(false);
  const [keep, setKeep] = useState(false);
  const [replace, setReplace] = useState(false);
  const [written, setWritten] = useState<string>();
  const [refusal, setRefusal] = useState<string>();
  // Replacing is asked for by the settings the repository had when this
  // proposal was made, not by the ones it wrote itself.
  const [replaces] = useState(hasSettings);

  const check = () => {
    setChecking(true);
    setRefusal(undefined);
    setResult(undefined);
    setWritten(undefined);
    client.checkSetup(checkout.id, settings).then(
      (r) => {
        setChecking(false);
        setResult(r);
      },
      (e: Error) => {
        setChecking(false);
        setRefusal(setupRefusal(e.message));
      },
    );
  };
  const apply = () => {
    setRefusal(undefined);
    client.applySetup(checkout.id, settings, keep, replace).then(
      (r) => {
        setWritten(r.path);
        // The page stays on this repository though it now has settings.
        onApplied(checkout.id);
        void mutate((key) => Array.isArray(key) && key[0] === "repos-tests");
      },
      (e: Error) => setRefusal(setupRefusal(e.message)),
    );
  };
  const canApply = result !== undefined && (result.state === "passed" || (result.state === "failing" && keep)) && (!replaces || replace);
  const failing = result?.tests.filter((t) => t.result !== "passed") ?? [];
  const label = `Proposal ${number}`;

  return (
    <>
      <section className="card proposal" aria-label={label}>
        <div className="card-head">
          <span className="setup-proposal-name">
            <span className="file-label">
              <span className="mono t-strong ell">.redpact/settings.json</span>
            </span>
            {result ? (
              <span className="t-meta">{label}</span>
            ) : (
              <Badge color="secondary" variant="outline" size="sm">
                {replaces ? "Replaces settings" : "New file"}
              </Badge>
            )}
          </span>
          {result ? (
            <span className="setup-proposal-state">
              <span className="t-meta">Checked · {result.state}</span>
              <Button color="secondary" variant="ghost" size="sm" pill aria-expanded={shown} onClick={() => setShown(!shown)}>
                {shown ? "Hide" : "Show"}
              </Button>
            </span>
          ) : (
            <span className="t-meta">{label}</span>
          )}
        </div>
        {checking ? (
          <div className="list">
            {testNames(settings).map((name) => (
              <div key={name} className="list-row check-row">
                <span role="img" aria-label="Running" style={{ display: "flex" }}>
                  <LoadingIndicator aria-hidden="true" />
                </span>
                <span className="mono t-strong">{name}</span>
                <span className="t-meta ell">running</span>
              </div>
            ))}
          </div>
        ) : (
          (!result || shown) && (
            <pre className="log" aria-label="Proposed settings">
              {settings}
            </pre>
          )
        )}
        {!result && (
          <div className="proposal-foot">
            <Button color="primary" variant="solid" size="sm" pill disabled={checking} onClick={check}>
              {checking && <LoadingIndicator aria-hidden="true" />}
              {checking ? "Checking…" : "Check"}
            </Button>
            <span className="t-meta">{uiCopy.setupPage.checkDescription}</span>
          </div>
        )}
        {refusal && !result && (
          <p role="alert" className="tone-idle setup-refusal">
            {refusal}
          </p>
        )}
      </section>
      {result && (
        <section className="card proposal" aria-label={`Check of proposal ${number}`}>
          <div className="card-head">
            <span className="setup-proposal-name">
              <h3 className="t-strong t-body">Check of proposal {number}</h3>
              <Badge color={CHECK_BADGE[result.state].color} variant="outline" size="sm">
                {CHECK_BADGE[result.state].label}
              </Badge>
            </span>
            <Button color="secondary" variant="ghost" size="sm" pill disabled={written !== undefined} onClick={check}>
              Check again
            </Button>
          </div>
          <div className="list">
            {result.tests.map((t) => (
              <div key={t.name} className="list-row check-row">
                {t.result === "passed" ? (
                  <span role="img" aria-label="Passed" className="tone-pass" style={{ display: "flex" }}>
                    <CircleCheck className="icon" aria-hidden="true" />
                  </span>
                ) : (
                  <span role="img" aria-label="Failed" className="tone-idle" style={{ display: "flex" }}>
                    <CircleX className="icon" aria-hidden="true" />
                  </span>
                )}
                <span className="mono t-strong">{t.name}</span>
                <span className="t-meta ell">
                  {t.result} · exit {t.exitCode}
                  {t.detail && ` · ${t.detail}`}
                </span>
              </div>
            ))}
          </div>
          {failing.map((t) => (
            <LogView key={t.name} label={`${t.name} log tail`} text={t.logTail || "(no output)"} />
          ))}
          {result.warnings.map((w) => (
            <p key={w} className="t-meta tone-warn setup-refusal">
              {w}
            </p>
          ))}
          {written === undefined && (
            <div className="proposal-foot">
              {result.state !== "passed" && (
                <Button
                  color="primary"
                  variant="solid"
                  size="sm"
                  pill
                  disabled={!onSend}
                  onClick={() => onSend?.(checkReport(number, result))}
                >
                  Send result to agent
                </Button>
              )}
              <span style={{ flex: "1 1 auto" }} />
              {result.state === "failing" && (
                <Checkbox
                  label={failing.length === 1 ? uiCopy.setupPage.keepFailure : uiCopy.setupPage.keepFailures}
                  checked={keep}
                  onCheckedChange={(on) => setKeep(on === true)}
                />
              )}
              {replaces && (
                <Checkbox label="Replace the current settings" checked={replace} onCheckedChange={(on) => setReplace(on === true)} />
              )}
              <Button
                color={result.state === "passed" ? "primary" : "secondary"}
                variant={result.state === "passed" ? "solid" : "outline"}
                size="sm"
                pill
                disabled={!canApply}
                onClick={apply}
              >
                Apply
              </Button>
            </div>
          )}
          {refusal && (
            <p role="alert" className="tone-idle setup-refusal">
              {refusal}
            </p>
          )}
        </section>
      )}
      {written && (
        <Toast
          key={written}
          color="success"
          title={`Settings written to ${repo.name}`}
          description={uiCopy.setupPage.commitSettings(repo.name)}
          actions={
            <button type="button" className="toast-link" onClick={() => void copyText(written)}>
              Copy path
            </button>
          }
        />
      )}
    </>
  );
}

// testNames are the tests a proposal names, for the rows of a running check.
function testNames(settings: string): string[] {
  try {
    const tests = (JSON.parse(settings) as { tests?: unknown }).tests;
    return tests && typeof tests === "object" && !Array.isArray(tests) ? Object.keys(tests) : [];
  } catch {
    return [];
  }
}
