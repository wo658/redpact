import { uiCopy } from "../../ui/copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { useId } from "react";

// PushDialog asks once per repository and origin before Redpact pushes a
// branch and opens a pull request (decision 0025).
export function PushDialog({
  remote,
  branch,
  into,
  onPush,
  onClose,
}: {
  remote: string;
  branch: string;
  into: string;
  onPush: () => void;
  onClose: () => void;
}) {
  const id = useId();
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
            Push to origin?
          </h2>
        </div>
        <div className="dialog-body">
          <p>{uiCopy.pushDialog.confirmation(<code>{branch}</code>, <code>{remote}</code>, <code>{into}</code>)}</p>
          <p className="t-meta">{uiCopy.pushDialog.consentScope}</p>
          <div className="dialog-actions">
            <Button type="button" color="secondary" variant="ghost" pill onClick={onClose}>
              Cancel
            </Button>
            <Button type="button" color="primary" pill autoFocus onClick={onPush}>
              Push and open the pull request
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
}
