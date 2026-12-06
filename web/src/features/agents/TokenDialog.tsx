import { uiCopy } from "../../ui/copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Input } from "@openai/apps-sdk-ui/components/Input";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError } from "../../api/client";
import { useClient } from "../../api/context";
import type { AgentSignIn } from "../../api/types";

export type TokenAction = "store" | "replace" | "remove";

const titles: Record<TokenAction, string> = {
  store: uiCopy.tokenDialog.storeTitle,
  replace: uiCopy.tokenDialog.replaceTitle,
  remove: uiCopy.tokenDialog.removeTitle,
};

function refusal(code: string): string {
  switch (code) {
    case "invalid_token":
      return uiCopy.tokenDialog.invalidToken;
    case "config_error":
      return uiCopy.tokenDialog.configError;
    default:
      return `The runtime refused: ${code}`;
  }
}

// TokenDialog stores, replaces or removes the setup token agents sign in
// with (0011). The token stays in the password field, never in React state,
// and the field is emptied as soon as the request ends; the runtime never
// answers it back. Replacing and removing ask once more, since an agent
// started afterwards signs in differently.
export function TokenDialog({ action, onClose, onDone }: { action: TokenAction; onClose: () => void; onDone: (s: AgentSignIn) => void }) {
  const client = useClient();
  const field = useRef<HTMLInputElement>(null);
  const [confirming, setConfirming] = useState(action === "remove");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const send = async () => {
    setBusy(true);
    setError(undefined);
    try {
      if (action === "remove") {
        onDone(await client.clearAgentToken());
        return;
      }
      onDone(await client.storeAgentToken(field.current?.value ?? ""));
    } catch (e) {
      setError(refusal(e instanceof ApiError ? e.code : String(e)));
      setConfirming(action === "remove");
    } finally {
      if (field.current) {
        field.current.value = "";
      }
      setBusy(false);
    }
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (action !== "remove" && !field.current?.value) {
      setError(uiCopy.tokenDialog.missingToken);
      return;
    }
    if (action === "replace" && !confirming) {
      setConfirming(true);
      return;
    }
    void send();
  };

  const primary =
    action === "remove" ? "Remove token" : action === "replace" ? (confirming ? "Yes, replace it" : "Replace token") : "Store token";

  return (
    <div className="modal-backdrop" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <form role="dialog" aria-modal="true" aria-labelledby="token-dialog-title" className="card card-pad modal" onSubmit={submit}>
        <h2 className="t-section" id="token-dialog-title">
          {titles[action]}
        </h2>
        {action === "remove" ? (
          <p className="t-body">{uiCopy.tokenDialog.removalInstructions}</p>
        ) : (
          <>
            <p className="t-body">{uiCopy.tokenDialog.storageInstructions}</p>
            <label className="t-label" htmlFor="setup-token">
              Setup token
            </label>
            <Input
              id="setup-token"
              ref={field}
              type="password"
              autoComplete="off"
              spellCheck={false}
              autoFocus
              readOnly={confirming}
              disabled={busy}
              invalid={Boolean(error)}
            />
          </>
        )}
        {action === "replace" && confirming && (
          <p className="t-body" role="status">
            {uiCopy.tokenDialog.replacementInstructions}
          </p>
        )}
        {error && (
          <p className="t-meta tone-fail" role="alert">
            {error}
          </p>
        )}
        <div className="modal-actions">
          <Button color="secondary" variant="ghost" size="sm" pill type="button" onClick={onClose}>
            Cancel
          </Button>
          <Button color={action === "remove" ? "danger" : "primary"} size="sm" pill type="submit" disabled={busy}>
            {primary}
          </Button>
        </div>
      </form>
    </div>
  );
}
