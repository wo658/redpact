import { LoadingIndicator } from "@openai/apps-sdk-ui/components/Indicator";
import { StateMessage } from "./StateMessage";

// Status stands in for data still loading, or that failed to load.
export function Status({ loading, error }: { loading: boolean; error?: string }) {
  if (error) {
    return <StateMessage kind="error" title={`Could not load: ${error}`} />;
  }
  if (loading) {
    return (
      // A div: the SDK indicator is a div, which a <p> may not hold.
      <div className="t-meta row status" role="status">
        <LoadingIndicator aria-hidden="true" />
        Loading…
      </div>
    );
  }
  return null;
}
