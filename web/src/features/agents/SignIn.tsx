import { uiCopy } from "../../ui/copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { useCallback, useState } from "react";
import { useAgentSignIn } from "../../api/queries";
import type { AgentSignIn } from "../../api/types";
import { Status } from "../../ui/status";
import { LoginDialog } from "./LoginDialog";
import { TokenDialog, type TokenAction } from "./TokenDialog";

// SignIn: how the agents Redpact starts sign in. Settings shows it as one
// of its groups.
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
            <span className="t-meta">{data.tokenStored ? uiCopy.signIn.tokenStored : uiCopy.signIn.tokenMissing}</span>
            <span className="row">
              <Button color="primary" variant="soft" size="sm" pill onClick={() => setSigningIn(true)}>
                {data.tokenStored ? "Sign in again…" : uiCopy.signIn.signIn}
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
