import { uiCopy } from "../../ui/copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Fragment, useCallback, useState } from "react";
import { useAgentLimits, useAgentSignIn } from "../../api/queries";
import type { AgentLimits, AgentSignIn } from "../../api/types";
import { limitsRow } from "../../model/limits";
import { Status } from "../../ui/status";
import { LoginDialog } from "./LoginDialog";
import { TokenDialog, type TokenAction } from "./TokenDialog";

// PermissionsTab: what each agent Redpact starts may do (0007), read from
// the runtime and fixed by it, and how those agents sign in (0011).
export function PermissionsTab() {
  return (
    <>
      <Limits />
      <SignIn />
    </>
  );
}

function Limits() {
  const { data, loading, error } = useAgentLimits();
  return (
    <section aria-labelledby="h-limits">
      <div className="section-title">
        <h2 className="t-section" id="h-limits">
          Limits
        </h2>
      </div>
      {data ? <LimitsTable limits={data} /> : <Status loading={loading} error={error} />}
    </section>
  );
}

function LimitsTable({ limits }: { limits: AgentLimits }) {
  return (
    <>
      <div className="card">
        <table className="ag-table" aria-label="Limits">
          <thead>
            <tr className="t-label">
              <th scope="col">Role</th>
              <th scope="col">Writes</th>
              <th scope="col">Commands and tools</th>
              <th scope="col">Network</th>
              <th scope="col">Time limit</th>
            </tr>
          </thead>
          <tbody>
            {limits.roles.map((r) => {
              const row = limitsRow(r, limits.timeoutMinutes);
              return (
                <tr key={r.role}>
                  <th scope="row">{r.role}</th>
                  <td>{row.writes}</td>
                  <td style={{ whiteSpace: "normal" }}>
                    {row.tools.map((t, i) => (
                      <Fragment key={t.text}>
                        {i > 0 && ", "}
                        {t.code ? <code>{t.text}</code> : t.text}
                      </Fragment>
                    ))}
                    {row.commits && "; Redpact commits"}
                  </td>
                  <td>{row.network}</td>
                  <td>{row.time}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <p className="t-meta card-note">
        {uiCopy.permissionsTab.harnessLimits(limits.harness === "claude" ? "Claude Code" : limits.harness)}
      </p>
      <p className="t-meta card-note">
        {uiCopy.permissionsTab.unreadablePaths(
          limits.unreadable.map((p, i) => (
            <Fragment key={p}>
              {i > 0 && ", "}
              <code>{p}</code>
            </Fragment>
          )),
          limits.dataFolderUnreadable && " and Redpact's data folder",
        )}
      </p>
    </>
  );
}

// SignIn: how agents sign in. Settings shows it too, as one of
// its groups.
export function SignIn({ group = false }: { group?: boolean }) {
  const { data, loading, error, set } = useAgentSignIn();
  const [action, setAction] = useState<TokenAction>();
  const [signingIn, setSigningIn] = useState(false);
  const onSignedIn = useCallback(
    (s: AgentSignIn) => {
      set(s);
      setSigningIn(false);
    },
    [set],
  );
  const closeSignIn = useCallback(() => setSigningIn(false), []);
  return (
    <section aria-labelledby="h-signin">
      <div className={group ? "section-title set-title" : "section-title"}>
        {group ? (
          <h3 className="t-body t-strong" id="h-signin">
            Sign-in
          </h3>
        ) : (
          <h2 className="t-section" id="h-signin">
            Sign-in
          </h2>
        )}
      </div>
      {!data ? (
        <Status loading={loading} error={error} />
      ) : (
        <div className="card list">
          <div className="list-row" style={{ gridTemplateColumns: "160px minmax(0, 1fr) auto" }}>
            <span className="t-strong">Claude setup token</span>
            <span className="t-meta">{data.tokenStored ? uiCopy.permissionsTab.tokenStored : uiCopy.permissionsTab.tokenMissing}</span>
            <span className="row">
              <Button color="primary" variant="soft" size="sm" pill onClick={() => setSigningIn(true)}>
                {data.tokenStored ? "Sign in again…" : uiCopy.permissionsTab.signIn}
              </Button>
              {data.tokenStored ? (
                <>
                  <Button color="secondary" variant="outline" size="sm" pill onClick={() => setAction("replace")}>
                    Replace token…
                  </Button>
                  <Button color="secondary" variant="ghost" size="sm" pill onClick={() => setAction("remove")}>
                    Remove
                  </Button>
                </>
              ) : (
                <Button color="secondary" variant="outline" size="sm" pill onClick={() => setAction("store")}>
                  Store token…
                </Button>
              )}
            </span>
          </div>
          <div className="list-row" style={{ gridTemplateColumns: "160px minmax(0, 1fr)" }}>
            <span className="t-strong">Codex CLI</span>
            <span className="t-meta">
              Run <code>codex login</code> in a terminal on this machine with the account that runs Redpact. Check your session with{" "}
              <code>codex login status</code>.
            </span>
          </div>
        </div>
      )}
      {signingIn && <LoginDialog onClose={closeSignIn} onDone={onSignedIn} />}
      {action && (
        <TokenDialog
          action={action}
          onClose={() => setAction(undefined)}
          onDone={(s) => {
            set(s);
            setAction(undefined);
          }}
        />
      )}
    </section>
  );
}
