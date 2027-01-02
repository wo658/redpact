import { useEffect, useState } from "react";
import type { Check, LoginFlow, State } from "@/api/generated/agent";
import type { LimitsView, SkillsOverview } from "@/api/generated/api";
import type { Harness } from "@/api/generated/evidence";
import { InlineAlert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Field, FieldLabel } from "@/components/ui/field";
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Spinner } from "@/components/ui/spinner";
import { useResource, type Read, type Write } from "./resource";
import { Row } from "./machine-settings";

const harnesses: Record<Harness, string> = {
  claude: "Claude Code",
  codex: "Codex",
  agy: "Antigravity CLI",
};

const harnessOrder: Harness[] = ["claude", "codex", "agy"];

function harnessLabel(h?: Harness) {
  return h ? (harnesses[h] ?? h) : harnesses.claude;
}

// AgentSettings is how the agents Redpact starts sign in, what each role may
// do and where the entry skill is for the agents people run themselves.
export function AgentSettings({ read, write, projectId }: { read: Read; write?: Write; projectId?: string }) {
  const [limitsRevision, setLimitsRevision] = useState(0);
  return (
    <div className="flex flex-col divide-y">
      <SignIn read={read} write={write} onHarnessChange={() => setLimitsRevision((n) => n + 1)} />
      <Limits read={read} revision={limitsRevision} />
      <Skills read={read} projectId={projectId} />
    </div>
  );
}

// Statuses in which a sign-in from the browser still moves on its own.
const moving = new Set(["starting", "open", "finishing"]);

function SignIn({ read, write, onHarnessChange }: { read: Read; write?: Write; onHarnessChange: () => void }) {
  const [revision, setRevision] = useState(0);
  const [changed, setChanged] = useState<State>();
  const [token, setToken] = useState("");
  const [code, setCode] = useState("");
  const [pending, setPending] = useState(false);
  const [problem, setProblem] = useState("");
  const [login, setLogin] = useState<LoginFlow>();
  const [poll, setPoll] = useState(0);
  const started = !!login && moving.has(login.status);
  const flow = useResource<LoginFlow>(read, started ? "agentSignIn/login" : "", poll);
  const polled = started ? flow.data : undefined;
  // A sign-in that ended on its own changed how agents sign in, so the
  // state is read again.
  const ended = !!polled && !moving.has(polled.status);
  const following = started && !ended;
  const current = polled ?? login;
  const loaded = useResource<State>(read, "agentSignIn", revision + (ended ? 1 : 0));
  const state = ended ? loaded.data : (changed ?? loaded.data);
  const activeHarness: Harness = state?.harness ?? "claude";
  const isClaude = activeHarness === "claude";
  const [checking, setChecking] = useState(0);
  const check = useResource<Check>(read, checking ? "agentSignIn:check" : "", checking);
  useEffect(() => {
    if (!following || flow.loading) {
      return;
    }
    // The CLI shows the sign-in URL after a moment; wait for it.
    const timer = window.setTimeout(() => setPoll((n) => n + 1), 1000);
    return () => window.clearTimeout(timer);
  }, [following, flow.loading]);
  async function act(action: () => Promise<void>, failure: string) {
    if (!write || pending) {
      return;
    }
    setPending(true);
    setProblem("");
    try {
      await action();
    } catch {
      setProblem(failure);
    } finally {
      setPending(false);
    }
  }
  return (
    <section aria-label="Agent sign-in" className="flex flex-col gap-3 pb-4">
      <div className="flex items-center justify-between gap-2">
        <h3 className="font-medium">Agent sign-in</h3>
        <Button size="sm" variant="ghost" disabled={check.loading} onClick={() => setChecking((n) => n + 1)}>
          Check sign-in
        </Button>
      </div>
      {loaded.loading && !state ? (
        <Spinner aria-label="Loading the sign-in" />
      ) : !state ? (
        <InlineAlert>Couldn’t read how agents sign in.</InlineAlert>
      ) : (
        <>
          {write ? (
            <Field>
              <FieldLabel htmlFor="agent-harness">Agent CLI</FieldLabel>
              <Select
                value={activeHarness}
                disabled={pending}
                onValueChange={(value) => {
                  if (value === activeHarness) {
                    return;
                  }
                  void act(async () => {
                    const next = (await write("agentSignIn/harness", { harness: value }, "PUT")) as State;
                    setChanged(next);
                    setLogin(undefined);
                    setChecking(0);
                    onHarnessChange();
                  }, "Couldn’t switch the agent CLI.");
                }}
              >
                <SelectTrigger id="agent-harness" aria-label="Agent CLI">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {harnessOrder.map((h) => (
                      <SelectItem key={h} value={h}>
                        {harnesses[h]}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
          ) : (
            <Row name="Agent CLI">{harnessLabel(activeHarness)}</Row>
          )}
          <Row name="Agents sign in with">{state.way === "token" ? "Setup token stored" : `${harnessLabel(activeHarness)} login`}</Row>
        </>
      )}
      {check.loading && <Spinner aria-label="Checking the sign-in" />}
      {check.failed && <InlineAlert>Couldn’t check the sign-in.</InlineAlert>}
      {check.data && !check.loading && (
        <>
          <Row name={harnessLabel(check.data.harness ?? activeHarness)}>
            {!check.data.cli.installed ? "Not installed" : check.data.cli.loggedIn ? "Logged in" : "Not logged in"}
          </Row>
          <Row name="Agents">{check.data.ready ? "Ready" : "Can’t sign in"}</Row>
          {check.data.error && <p className="text-xs text-muted-foreground">{check.data.error}</p>}
        </>
      )}
      {write && isClaude && state?.tokenStored && (
        <Button
          size="sm"
          variant="outline"
          className="self-start"
          disabled={pending}
          onClick={() =>
            void act(async () => {
              setChanged((await write("agentSignIn/token")) as State);
              setLogin(undefined);
            }, "Couldn’t remove the token.")
          }
        >
          Remove token
        </Button>
      )}
      {write && isClaude && state && !state.tokenStored && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            const value = token.trim();
            if (!value) {
              return;
            }
            void act(async () => {
              const next = (await write("agentSignIn/token", { token: value }, "PUT")) as State;
              setToken("");
              setChanged(next);
              setLogin(undefined);
            }, "Couldn’t store this token.");
          }}
        >
          <Field>
            <FieldLabel htmlFor="setup-token">Setup token</FieldLabel>
            <Input
              id="setup-token"
              type="password"
              autoComplete="off"
              placeholder="From claude setup-token"
              value={token}
              onChange={(e) => setToken(e.target.value)}
            />
          </Field>
          <div className="flex flex-wrap gap-2">
            <Button size="sm" type="submit" disabled={pending || !token.trim()}>
              Store token
            </Button>
            {!following && (
              <Button
                size="sm"
                type="button"
                variant="outline"
                disabled={pending}
                onClick={() =>
                  void act(async () => {
                    setLogin((await write("agentSignIn/login", {})) as LoginFlow);
                    setPoll((n) => n + 1);
                  }, "Couldn’t start the sign-in.")
                }
              >
                Sign in with Claude
              </Button>
            )}
          </div>
        </form>
      )}
      {write && isClaude && current && following && (
        <div className="flex flex-col gap-2 rounded-lg border p-3">
          {current.status === "starting" && <p role="status">Starting the sign-in…</p>}
          {current.url && (
            <a className="text-primary underline underline-offset-4" href={current.url} target="_blank" rel="noreferrer">
              Open the sign-in page
            </a>
          )}
          {current.wantsCode && (
            <form
              className="flex flex-col gap-2"
              onSubmit={(e) => {
                e.preventDefault();
                const value = code.trim();
                if (!value) {
                  return;
                }
                void act(async () => {
                  const next = (await write("agentSignIn/login:submitCode", { code: value })) as LoginFlow;
                  setCode("");
                  setLogin(next);
                  setPoll((n) => n + 1);
                  if (!moving.has(next.status)) {
                    setChanged(undefined);
                    setRevision((n) => n + 1);
                  }
                }, "Couldn’t send the code.");
              }}
            >
              <Field>
                <FieldLabel htmlFor="login-code">Code from the sign-in page</FieldLabel>
                <Input id="login-code" autoComplete="off" value={code} onChange={(e) => setCode(e.target.value)} />
              </Field>
              <Button size="sm" type="submit" className="self-start" disabled={pending || !code.trim()}>
                Submit code
              </Button>
            </form>
          )}
          {current.status === "finishing" && <p role="status">Storing the token…</p>}
          <Button
            size="sm"
            variant="ghost"
            className="self-start"
            disabled={pending}
            onClick={() =>
              void act(async () => {
                setLogin((await write("agentSignIn/login")) as LoginFlow);
              }, "Couldn’t cancel the sign-in.")
            }
          >
            Cancel sign-in
          </Button>
        </div>
      )}
      {isClaude && current?.status === "failed" && <InlineAlert>{current.error || "The sign-in failed."}</InlineAlert>}
      {isClaude && current?.status === "done" && <p role="status">Signed in.</p>}
      {problem && <InlineAlert>{problem}</InlineAlert>}
    </section>
  );
}

function Limits({ read, revision }: { read: Read; revision: number }) {
  const state = useResource<LimitsView>(read, "agentLimits", revision);
  const limits = state.data;
  return (
    <section aria-label="Agent limits" className="flex flex-col gap-2 py-4">
      <h3 className="font-medium">Limits</h3>
      {state.loading ? (
        <Spinner aria-label="Loading agent limits" />
      ) : !limits ? (
        <InlineAlert>Couldn’t read the agent limits.</InlineAlert>
      ) : (
        <>
          <Row name="Agent">{harnessLabel(limits.harness)}</Row>
          <Row name="Time limit">{limits.timeoutMinutes} minutes</Row>
          <h4 className="pt-2 text-xs font-medium text-muted-foreground">Folders no agent reads</h4>
          <ul>
            {limits.unreadable.map((folder) => (
              <li key={folder} className="font-mono text-xs break-all">
                {folder}
              </li>
            ))}
            {limits.dataFolderUnreadable && <li className="text-xs">Redpact’s data folder</li>}
          </ul>
          <ul className="flex flex-col gap-2 pt-2">
            {limits.roles.map((role) => (
              <li key={role.role} className="flex flex-col gap-0.5 rounded-lg border p-2">
                <div className="flex flex-wrap justify-between gap-2">
                  <span className="font-medium capitalize">{role.role}</span>
                  <span className="text-xs text-muted-foreground">
                    Writes {role.writes === "worktree" ? "its worktree" : "nothing"} · Network {role.network}
                  </span>
                </div>
                <p className="font-mono text-xs break-all">{role.tools.join(", ") || "No tools"}</p>
                {role.denied.length > 0 && (
                  <p className="font-mono text-xs break-all text-muted-foreground">Denied: {role.denied.join(", ")}</p>
                )}
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}

const targets = { claude: "Claude Code", codex: "Codex" } as const;
const places = { installed: "Installed", not_installed: "Not installed", no_worktree: "Folder missing" } as const;

function Skills({ read, projectId }: { read: Read; projectId?: string }) {
  const state = useResource<SkillsOverview>(read, "skills" + (projectId ? "?project=" + encodeURIComponent(projectId) : ""), 0);
  return (
    <section aria-label="Skills" className="flex flex-col gap-2 pt-4">
      <h3 className="font-medium">Redpact skill</h3>
      {state.loading ? (
        <Spinner aria-label="Loading skills" />
      ) : !state.data ? (
        <InlineAlert>Couldn’t find where the skill is.</InlineAlert>
      ) : (
        state.data.agents.map((group) => (
          <div key={group.target} className="flex flex-col gap-1.5">
            <h4 className="text-xs font-medium text-muted-foreground">{targets[group.target] ?? group.target}</h4>
            {group.places.map((place) => (
              <div key={place.scope + (place.repoId ?? "")} className="flex flex-col gap-0.5">
                <Row name={place.scope === "user" ? "For you" : (place.repoName ?? "Repository")}>{places[place.state] ?? place.state}</Row>
                {place.state !== "installed" && place.install && <code className="text-xs break-all">{place.install}</code>}
              </div>
            ))}
          </div>
        ))
      )}
    </section>
  );
}
