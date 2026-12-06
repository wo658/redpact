import { uiCopy } from "../../ui/copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Checkbox } from "@openai/apps-sdk-ui/components/Checkbox";
import { Textarea } from "@openai/apps-sdk-ui/components/Textarea";
import { useId, useState } from "react";
import { defaultCases, type FixTarget } from "../../model/review";

// ChangeRequestDialog asks the worktree's agent for changes (decision 0014).
// For a fix it also offers the failed cases of the last run: the runtime adds
// their names, messages and log lines to the request (0020).
export function ChangeRequestDialog({
  title,
  initial = "",
  targets = [],
  busy,
  error,
  onSend,
  onClose,
}: {
  title: string;
  initial?: string;
  targets?: FixTarget[];
  busy: boolean;
  error?: string;
  onSend: (body: string, failures?: { test: string; cases: number[] }) => void;
  onClose: () => void;
}) {
  const id = useId();
  const [text, setText] = useState(initial);
  const [which, setWhich] = useState(0);
  const target = targets[which];
  const [picked, setPicked] = useState<number[]>(() => (target ? defaultCases(target) : []));
  const body = text.trim();
  const failures = target && picked.length > 0 ? { test: target.test, cases: picked.toSorted((a, b) => a - b) } : undefined;
  const ready = !busy && (body !== "" || failures !== undefined);

  const pick = (index: number, on: boolean) => setPicked((p) => (on ? [...p, index] : p.filter((n) => n !== index)));

  return (
    <div
      className="dialog-backdrop"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) {
          onClose();
        }
      }}
    >
      <div
        className="dialog card"
        role="dialog"
        aria-modal="true"
        aria-labelledby={`${id}-title`}
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            e.stopPropagation();
            onClose();
          }
        }}
      >
        <div className="card-head">
          <h2 className="t-section" id={`${id}-title`}>
            {title}
          </h2>
        </div>
        <form
          className="dialog-body"
          onSubmit={(e) => {
            e.preventDefault();
            if (ready) {
              onSend(body, failures);
            }
          }}
        >
          <p className="t-meta">{uiCopy.changeRequestDialog.instructions}</p>
          {targets.length > 1 && (
            <label className="dialog-field">
              <span className="t-label">Test</span>
              <select
                value={which}
                onChange={(e) => {
                  const next = Number(e.target.value);
                  setWhich(next);
                  setPicked(defaultCases(targets[next]));
                }}
              >
                {targets.map((t, i) => (
                  <option key={t.test} value={i}>
                    {t.test}
                  </option>
                ))}
              </select>
            </label>
          )}
          {target && (
            <fieldset className="dialog-field">
              <legend className="t-label">Failed cases of {target.test}</legend>
              {target.cases.map((c) => (
                <Checkbox
                  key={c.index}
                  checked={picked.includes(c.index)}
                  onCheckedChange={(on) => pick(c.index, on)}
                  label={
                    <span>
                      <span className="mono">{c.name}</span>
                      {!c.isNew && <span className="t-meta">{uiCopy.changeRequestDialog.baseFailure}</span>}
                    </span>
                  }
                />
              ))}
            </fieldset>
          )}
          <label className="dialog-field" htmlFor={`${id}-text`}>
            <span className="t-label">{target ? uiCopy.changeRequestDialog.requestPlaceholder : "What should change"}</span>
          </label>
          <Textarea id={`${id}-text`} rows={5} value={text} autoFocus onChange={(e) => setText(e.target.value)} />
          {error && (
            <p role="alert" className="tone-fail">
              {error}
            </p>
          )}
          <div className="dialog-actions">
            <Button type="button" color="secondary" variant="ghost" pill onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" color="primary" pill disabled={!ready}>
              Send
            </Button>
          </div>
        </form>
      </div>
    </div>
  );
}
