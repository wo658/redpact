import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Textarea } from "@openai/apps-sdk-ui/components/Textarea";
import { Check, CircleX } from "lucide-react";
import { useState } from "react";
import { createRoot } from "react-dom/client";
import { applyTextScale, storedTextScale } from "./features/settings/textScale";
import { applyTheme, storedTheme } from "./features/settings/theme";
import { copyText } from "./ui/clipboard";
import { RedpactMark } from "./ui/RedpactMark";
import { StateMessage } from "./ui/StateMessage";
import "./index.css";

function SignIn() {
  const [status, setStatus] = useState<"idle" | "copied" | "manual">("idle");
  const safari = /Macintosh/.test(navigator.userAgent) && /Version\/.+Safari\//.test(navigator.userAgent);
  const command = safari ? "REDPACT_BROWSER=Safari redpact open" : "redpact open";
  const browser = safari ? "Safari" : "my default browser";
  const destination = location.origin + location.pathname + location.hash;
  const expired = new URLSearchParams(location.search).has("code");
  const request = [
    `I was opening ${destination} in ${browser}, but Redpact ${expired ? "says the sign-in link expired or was already used" : "requires a local sign-in"}.`,
    `On this computer, run \`${command}\`. Once signed in, open the original Redpact page in the same browser.`,
  ].join("\n");
  async function copy() {
    try {
      await copyText(request);
      setStatus("copied");
    } catch {
      setStatus("manual");
    }
  }
  return (
    <main className="rp shell-main">
      <div className="offline">
        <StateMessage
          kind="error"
          heading={1}
          icon={CircleX}
          title={expired ? "Sign in to Redpact again" : "Sign in to Redpact"}
          description={
            <>
              <p>{expired ? "The link expired or was already used." : "This browser needs to sign in to your local runtime."}</p>
              <p>
                Ask your coding agent for help, or run <code>{command}</code> in Terminal.
              </p>
              <div role="status">
                {status === "copied" && "Copied. Paste the request into your agent chat."}
                {status === "manual" && "Copy the request below and send it to your agent."}
              </div>
              {status === "manual" && <Textarea aria-label="Request for your agent" value={request} readOnly rows={4} />}
            </>
          }
          action={
            <Button color="primary" onClick={copy}>
              {status === "copied" ? <Check className="icon" aria-hidden="true" /> : <RedpactMark size={20} />}
              Copy request for agent
            </Button>
          }
        />
      </div>
    </main>
  );
}
applyTextScale(storedTextScale());
applyTheme(storedTheme());
createRoot(document.getElementById("root")!).render(<SignIn />);
