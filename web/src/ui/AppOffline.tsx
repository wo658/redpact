import { uiCopy } from "./copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { CircleX, RotateCcw } from "lucide-react";
import { StateMessage } from "./StateMessage";

// AppOffline fills the content when the runtime does not answer: nothing
// else can load until it does.
export function AppOffline({ onRetry }: { onRetry: () => void }) {
  return (
    <div className="offline">
      <StateMessage
        kind="error"
        heading={1}
        icon={CircleX}
        title={uiCopy.appOffline.cantReachTheRedpactRuntime}
        description={uiCopy.appOffline.startItWith}
        action={
          <Button color="secondary" variant="outline" onClick={onRetry}>
            <RotateCcw className="icon" aria-hidden="true" />
            Try again
          </Button>
        }
      />
    </div>
  );
}
