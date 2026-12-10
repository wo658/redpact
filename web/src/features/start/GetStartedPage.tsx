import { uiCopy } from "../../ui/copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { LoadingIndicator } from "@openai/apps-sdk-ui/components/Indicator";
import { Input } from "@openai/apps-sdk-ui/components/Input";
import { Check, Circle, CircleAlert, RefreshCw } from "lucide-react";
import { type ComponentType, type FormEvent, useState } from "react";
import { useSWRConfig } from "swr";
import { ApiError } from "../../api/client";
import { useClient } from "../../api/context";
import { useAgentSignInCheck, useCheckouts, useEnvironment, useProjects, useReposTests } from "../../api/queries";
import type { AgentSignIn, AgentSignInCheck, Checkout, Environment, Repo, RepoTests } from "../../api/types";
import { routeHref } from "../../model/route";
import { setupCheckout } from "../../model/setup";
import { PageHeader } from "../../ui/PageHeader";
import { Status } from "../../ui/status";

type StepId = "machine" | "claude" | "repos" | "tests" | "done";

const stepNames: Record<StepId, string> = {
  machine: "This machine",
  claude: "Claude",
  repos: "Repositories",
  tests: "Tests",
  done: "Done",
};

const order: StepId[] = ["machine", "claude", "repos", "tests", "done"];

// SignInDialog signs agents in from the browser; the shell passes the
// Agents page's, since features do not import each other.
export type SignInDialog = ComponentType<{ onClose: () => void; onDone: (s: AgentSignIn) => void }>;

type RepoRow = { repo: Repo; tests?: RepoTests; checkout?: Checkout };

// GetStartedPage takes a new machine from nothing to its first repository
// under Redpact: the tools it needs, how agents sign in to
// Claude, the repositories to add, and their test settings. Each step can be
// opened at any time; the page opens on the first that is not done.
export function GetStartedPage({ signIn: LoginDialog }: { signIn: SignInDialog }) {
  const env = useEnvironment();
  const check = useAgentSignInCheck();
  const known = useProjects();
  const checkouts = useCheckouts();
  const repos = known.data?.repos ?? [];
  const tests = useReposTests(repos.map((r) => r.id));
  const rows: RepoRow[] = repos.map((repo, i) => ({ repo, tests: tests.data?.[i], checkout: setupCheckout(repo, checkouts.data ?? []) }));

  const done: Record<StepId, boolean | undefined> = {
    machine: env.data && !env.data.checks.some((c) => c.level === "error"),
    claude: check.data?.ready,
    repos: known.data && repos.length > 0,
    tests: tests.data && repos.length > 0 && tests.data.every((t) => t.found),
    done: false,
  };
  const [picked, setPicked] = useState<StepId>();
  // Until every answer is in, the page cannot tell which step is first.
  const settled = order.slice(0, 4).every((s) => done[s] !== undefined || (s === "tests" && repos.length === 0 && known.data));
  const first = order.find((s) => !done[s]) ?? "done";
  const shown = picked ?? (settled ? first : undefined);
  const next = (from: StepId) => setPicked(order[order.indexOf(from) + 1]);

  return (
    <div className="page compact-page page-read">
      <PageHeader title={uiCopy.getStartedPage.title} />
      <div className="start-read">
        <p className="t-meta start-overview">{uiCopy.getStartedPage.overview}</p>
        <div className="start">
          <nav className="card start-steps" aria-label="Get started steps">
            <ol>
              {order.map((s, i) => {
                const state = s === "done" ? undefined : done[s] ? "Done" : s === shown ? undefined : "To do";
                return (
                  <li key={s}>
                    <button
                      type="button"
                      className={`start-step${s === shown ? " is-on" : ""}`}
                      aria-current={s === shown ? "step" : undefined}
                      onClick={() => setPicked(s)}
                    >
                      <StepMark done={Boolean(done[s])} number={i + 1} />
                      <span className="t-strong">{stepNames[s]}</span>
                      {state && <span className={`t-meta${state === "Done" ? " tone-pass" : ""}`}>{state}</span>}
                    </button>
                  </li>
                );
              })}
            </ol>
          </nav>
          <section className="card card-pad start-body">
            {!shown && <Status loading />}
            {shown === "machine" && <MachineStep env={env.data} error={env.error} onRefresh={env.refresh} onNext={() => next("machine")} />}
            {shown === "claude" && (
              <ClaudeStep
                check={check.data}
                loading={check.loading}
                onRefresh={check.refresh}
                dialog={LoginDialog}
                onNext={() => next("claude")}
              />
            )}
            {shown === "repos" && <ReposStep rows={rows} onNext={() => next("repos")} />}
            {shown === "tests" && <TestsStep rows={rows} loading={tests.loading} onNext={() => next("tests")} />}
            {shown === "done" && <DoneStep />}
          </section>
        </div>
      </div>
    </div>
  );
}

function StepMark({ done, number }: { done: boolean; number: number }) {
  if (done) {
    return (
      <span className="start-mark is-done" aria-hidden="true">
        <Check className="icon" />
      </span>
    );
  }
  return (
    <span className="start-mark" aria-hidden="true">
      {number}
    </span>
  );
}

function StepHead({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="start-head">
      <h2 className="t-section">{title}</h2>
      <p className="t-body">{children}</p>
    </div>
  );
}

function MachineStep({ env, error, onRefresh, onNext }: { env?: Environment; error?: string; onRefresh: () => void; onNext: () => void }) {
  return (
    <>
      <StepHead title={uiCopy.getStartedPage.machineTitle}>{uiCopy.getStartedPage.machineRequirements}</StepHead>
      {!env && <Status loading error={error} />}
      {env && (
        <ul className="start-checks">
          {env.checks.map((c) => (
            <li key={c.name}>
              <LevelIcon level={c.level} />
              <span className="t-strong">{c.version ? `${c.name} ${c.version}` : c.name}</span>
              {c.kind === "docker" && env.docker.addr && <span className="t-meta mono">{env.docker.addr}</span>}
              {c.level !== "ok" && (c.detail || c.install) && <span className="t-meta">{c.install || c.detail}</span>}
            </li>
          ))}
          {!env.docker.reachable && env.docker.fix && <li className="t-meta">{env.docker.fix}</li>}
        </ul>
      )}
      <div className="start-actions">
        <Button color="primary" onClick={onNext}>
          Continue
        </Button>
        <Button color="secondary" variant="outline" onClick={onRefresh}>
          <RefreshCw className="icon" aria-hidden="true" /> Check again
        </Button>
      </div>
    </>
  );
}

function LevelIcon({ level }: { level: "ok" | "error" | "warning" }) {
  if (level === "ok") {
    return <Check className="icon tone-pass" aria-label="OK" />;
  }
  return (
    <CircleAlert
      className={`icon ${level === "error" ? "tone-idle" : "tone-warn"}`}
      aria-label={level === "error" ? "Missing" : "Warning"}
    />
  );
}

// signInWords says how agents will sign in, or why they cannot.
function signInWords(c: AgentSignInCheck): string {
  if (c.error) {
    return uiCopy.getStartedPage.cliError(c.error);
  }
  if (!c.cli.installed) {
    return uiCopy.getStartedPage.cliMissing;
  }
  if (c.tokenStored) {
    return uiCopy.getStartedPage.storedToken;
  }
  if (c.cli.loggedIn) {
    return `Agents use the claude CLI's own login${c.cli.method ? ` (${c.cli.method})` : ""}.`;
  }
  return uiCopy.getStartedPage.signInRequired;
}

function ClaudeStep({
  check,
  loading,
  onRefresh,
  onNext,
  dialog: LoginDialog,
}: {
  check?: AgentSignInCheck;
  loading: boolean;
  onRefresh: () => void;
  onNext: () => void;
  dialog: SignInDialog;
}) {
  const [signingIn, setSigningIn] = useState(false);
  return (
    <>
      <StepHead title={uiCopy.getStartedPage.signInTitle}>{uiCopy.getStartedPage.signInInstructions}</StepHead>
      <p className="t-body start-state" role="status">
        {loading && !check ? (
          <>
            <LoadingIndicator size={14} /> Asking <code>claude auth status</code>…
          </>
        ) : check ? (
          <>
            {check.ready ? (
              <Check className="icon tone-pass" aria-hidden="true" />
            ) : (
              <Circle className="icon tone-warn" aria-hidden="true" />
            )}
            {signInWords(check)}
          </>
        ) : null}
      </p>
      <div className="start-actions">
        {check?.ready ? (
          <Button color="primary" onClick={onNext}>
            Continue
          </Button>
        ) : (
          <Button color="primary" onClick={() => setSigningIn(true)} disabled={check ? !check.cli.installed : true}>
            Sign in with Claude…
          </Button>
        )}
        <Button color="secondary" variant="outline" onClick={onRefresh}>
          <RefreshCw className="icon" aria-hidden="true" /> Check again
        </Button>
      </div>
      <p className="t-meta">{uiCopy.getStartedPage.subscriptionHelp}</p>
      {signingIn && (
        <LoginDialog
          onClose={() => setSigningIn(false)}
          onDone={() => {
            setSigningIn(false);
            onRefresh();
          }}
        />
      )}
    </>
  );
}

function ReposStep({ rows, onNext }: { rows: RepoRow[]; onNext: () => void }) {
  const client = useClient();
  const { mutate } = useSWRConfig();
  const [dir, setDir] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  const [added, setAdded] = useState<string>();
  // Only what a change of repositories changes; the sign-in check is slow.
  const refresh = () => mutate((key) => Array.isArray(key) && ["projects", "checkouts", "repos-tests"].includes(key[0] as string));

  const remove = async (c: Checkout, name: string) => {
    setBusy(true);
    setError(undefined);
    setAdded(undefined);
    try {
      await client.removeCheckout(c.id);
      await refresh();
    } catch (err) {
      setError(
        err instanceof ApiError && err.code === "has_runs"
          ? uiCopy.getStartedPage.repositoryHasRuns(name)
          : `Could not remove ${name}: ${err instanceof Error ? err.message : String(err)}`,
      );
    } finally {
      setBusy(false);
    }
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const path = dir.trim();
    if (!path) {
      setError(uiCopy.getStartedPage.missingPath);
      return;
    }
    setBusy(true);
    setError(undefined);
    try {
      const c = await client.addCheckout(path);
      // Keep this page open once the first repository makes a project.
      if (!window.location.hash.startsWith("#/start")) {
        window.location.hash = routeHref({ page: "start" });
      }
      await refresh();
      setAdded(c.path.split("/").filter(Boolean).pop() ?? c.path);
      setDir("");
    } catch (err) {
      setError(
        err instanceof ApiError && err.code === "not_repository"
          ? uiCopy.getStartedPage.invalidRepository(path)
          : `Could not add it: ${err instanceof Error ? err.message : String(err)}`,
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <StepHead title={uiCopy.getStartedPage.repositoryTitle}>{uiCopy.getStartedPage.repositoryInstructions}</StepHead>
      <form className="start-add" onSubmit={submit}>
        <label className="t-label" htmlFor="start-dir">
          {uiCopy.getStartedPage.pathLabel}
        </label>
        <div className="start-add-row">
          <Input
            id="start-dir"
            value={dir}
            onChange={(e) => setDir(e.target.value)}
            placeholder="~/work/web"
            autoComplete="off"
            spellCheck={false}
            disabled={busy}
            invalid={Boolean(error)}
          />
          <Button type="submit" color="primary" disabled={busy}>
            Add
          </Button>
        </div>
        {error && (
          <p className="t-meta tone-idle" role="alert">
            {error}
          </p>
        )}
        {added && !error && (
          <p className="t-meta tone-pass" role="status">
            Added {added}.
          </p>
        )}
        <p className="t-meta">{uiCopy.getStartedPage.terminalInstructions}</p>
      </form>
      {rows.length > 0 && (
        <ul className="start-repos" aria-label="Added repositories">
          {rows.map(({ repo, tests, checkout }) => (
            <li key={repo.id}>
              <span className="t-strong">{repo.name}</span>
              <span className="t-meta mono ell">
                {repo.path}
                {checkout?.branch ? ` · ${checkout.branch}` : ""}
              </span>
              <span className="start-repo-end">
                <SettingsWord tests={tests} />
                {/* Only a worktree no run named can go: runs bring it back. */}
                {checkout && checkout.lastRunId === null && (
                  <Button
                    color="secondary"
                    variant="ghost"
                    size="sm"
                    disabled={busy}
                    aria-label={`Remove ${repo.name}`}
                    onClick={() => void remove(checkout, repo.name)}
                  >
                    Remove
                  </Button>
                )}
              </span>
            </li>
          ))}
        </ul>
      )}
      <div className="start-actions">
        <Button color="primary" onClick={onNext} disabled={rows.length === 0}>
          Continue
        </Button>
      </div>
    </>
  );
}

function SettingsWord({ tests }: { tests?: RepoTests }) {
  if (!tests) {
    return null;
  }
  return tests.found ? <span className="t-meta tone-pass">Has settings</span> : <span className="t-meta tone-warn">No settings</span>;
}

function TestsStep({ rows, loading, onNext }: { rows: RepoRow[]; loading: boolean; onNext: () => void }) {
  const missing = rows.filter((r) => r.tests && !r.tests.found);
  return (
    <>
      <StepHead title={uiCopy.getStartedPage.testsTitle}>{uiCopy.getStartedPage.testInstructions}</StepHead>
      {rows.length === 0 && <p className="t-body">{uiCopy.getStartedPage.addRepositoryFirst}</p>}
      {loading && <Status loading />}
      {rows.length > 0 && missing.length === 0 && !loading && <p className="t-body">{uiCopy.getStartedPage.settingsComplete}</p>}
      {missing.length > 0 && (
        <ul className="start-repos">
          {missing.map(({ repo, checkout }) => (
            <li key={repo.id}>
              <span className="t-strong">{repo.name}</span>
              <span className="t-meta tone-warn">No settings</span>
              {checkout ? (
                <a className="start-link" href={routeHref({ page: "setup", checkout: checkout.id })} aria-label={`Set up ${repo.name}`}>
                  Set up
                </a>
              ) : (
                <span className="t-meta">No worktree yet</span>
              )}
            </li>
          ))}
        </ul>
      )}
      <div className="start-actions">
        <Button color="primary" onClick={onNext} disabled={rows.length === 0 || missing.length > 0}>
          Continue
        </Button>
      </div>
    </>
  );
}

function DoneStep() {
  return (
    <>
      <StepHead title={uiCopy.getStartedPage.doneTitle}>{uiCopy.getStartedPage.nextSteps}</StepHead>
      <div className="start-actions">
        <a className="start-link is-primary" href={routeHref({ page: "history", tab: "changes" })}>
          Open History
        </a>
      </div>
    </>
  );
}
