import { uiCopy } from "../../ui/copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Input } from "@openai/apps-sdk-ui/components/Input";
import { LoadingIndicator } from "@openai/apps-sdk-ui/components/Indicator";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError } from "../../api/client";
import { useClient } from "../../api/context";
import type { AgentLogin, AgentSignIn } from "../../api/types";

// waiting are the states in which the runtime is still working on its own.
const waiting = new Set<AgentLogin["status"]>(["starting", "finishing"]);

function refusal(code: string): string {
  switch (code) {
    case "invalid_code":
      return uiCopy.loginDialog.invalidCode;
    case "no_login":
      return uiCopy.loginDialog.expired;
    default:
      return `The runtime refused: ${code}`;
  }
}

// LoginDialog signs the agents Redpact starts in to Claude through the
// browser (0011): the runtime runs `claude setup-token`, the person signs in
// on the page it opens and pastes the code that page shows, and the runtime
// stores the token without ever showing it.
export function LoginDialog({ onClose, onDone }: { onClose: () => void; onDone: (s: AgentSignIn) => void }) {
  const client = useClient();
  const field = useRef<HTMLInputElement>(null);
  const [login, setLogin] = useState<AgentLogin>({ status: "starting", wantsCode: false });
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);

  const begin = useCallback(
    () =>
      client
        .startAgentLogin()
        .then(setLogin, (e: unknown) =>
          setLogin({ status: "failed", wantsCode: false, error: e instanceof ApiError ? refusal(e.code) : String(e) }),
        ),
    [client],
  );

  // Starting again comes from a button; the first start from opening.
  const start = () => {
    setError(undefined);
    setLogin({ status: "starting", wantsCode: false });
    void begin();
  };

  useEffect(() => {
    void begin();
  }, [begin]);

  // Follow the runtime while it starts the CLI or waits for the token.
  useEffect(() => {
    if (!waiting.has(login.status)) {
      return;
    }
    const timer = window.setInterval(() => {
      void client.getAgentLogin().then(setLogin, () => {});
    }, 1000);
    return () => window.clearInterval(timer);
  }, [client, login.status]);

  useEffect(() => {
    if (login.status === "done") {
      void client.getAgentSignIn().then(onDone, () => onClose());
    }
  }, [client, login.status, onDone, onClose]);

  const cancel = useCallback(() => {
    if (login.status !== "done") {
      void client.cancelAgentLogin().catch(() => {});
    }
    onClose();
  }, [client, login.status, onClose]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        cancel();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [cancel]);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const code = field.current?.value.trim() ?? "";
    if (!code) {
      setError(uiCopy.loginDialog.missingCode);
      return;
    }
    setBusy(true);
    setError(undefined);
    try {
      setLogin(await client.submitAgentLoginCode(code));
      if (field.current) {
        field.current.value = "";
      }
    } catch (err) {
      setError(refusal(err instanceof ApiError ? err.code : String(err)));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="modal-backdrop" onMouseDown={(e) => e.target === e.currentTarget && cancel()}>
      <form role="dialog" aria-modal="true" aria-labelledby="login-dialog-title" className="card card-pad modal" onSubmit={submit}>
        <h2 className="t-section" id="login-dialog-title">
          Sign in with Claude
        </h2>
        {login.status === "starting" && (
          <p className="t-body row" role="status">
            <LoadingIndicator size={14} /> Starting <code>claude setup-token</code>…
          </p>
        )}
        {login.status === "open" && login.url && (
          <>
            <p className="t-body">
              {uiCopy.loginDialog.signInInstructions(
                <a href={login.url} target="_blank" rel="noopener noreferrer">
                  Open the sign-in page
                </a>,
              )}
            </p>
            <label className="t-label" htmlFor="login-code">
              {uiCopy.loginDialog.codeLabel}
            </label>
            <Input
              id="login-code"
              ref={field}
              type="text"
              autoComplete="off"
              spellCheck={false}
              autoFocus
              disabled={busy}
              invalid={Boolean(error)}
            />
          </>
        )}
        {login.status === "finishing" && (
          <p className="t-body row" role="status">
            {uiCopy.loginDialog.savingToken(<LoadingIndicator size={14} />)}
          </p>
        )}
        {(login.status === "failed" || login.status === "canceled") && (
          <p className="t-meta tone-fail" role="alert">
            {login.error ?? "The sign-in stopped."}
          </p>
        )}
        <p className="t-meta">{uiCopy.loginDialog.tokenPrivacy}</p>
        {error && (
          <p className="t-meta tone-fail" role="alert">
            {error}
          </p>
        )}
        <div className="modal-actions">
          <Button color="secondary" variant="ghost" size="sm" pill type="button" onClick={cancel}>
            Cancel
          </Button>
          {login.status === "failed" || login.status === "canceled" ? (
            <Button color="primary" size="sm" pill type="button" onClick={start}>
              Start again
            </Button>
          ) : (
            <Button color="primary" size="sm" pill type="submit" disabled={busy || login.status !== "open"}>
              Finish
            </Button>
          )}
        </div>
      </form>
    </div>
  );
}
