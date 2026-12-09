import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { routeHref } from "../../model/route";
import type { AppMessage, BridgeMessage } from "../../model/reportBridge";
import { type ReportData, type ReportFormat, reportDocument } from "../../model/reportDocument";
import { appPalette } from "../../ui/reportPalette";

// ReportFrame shows a work report as the page the agent made, the way a Claude
// artifact is shown: it fills the report's pane and scrolls
// on its own. The page runs its scripts, but the sandbox gives it an origin
// of its own, no forms, no windows and no way to move the app; the app's
// frame-src keeps the frame itself on this origin. The page reaches the app
// only through the bridge's messages, which are checked here.
export function ReportFrame({
  checkoutId,
  text,
  format,
  data,
}: {
  checkoutId: string;
  text: string;
  format: ReportFormat;
  data: ReportData;
}) {
  const theme = useTheme();
  const frame = useRef<HTMLIFrameElement>(null);
  // The page starts in the theme of the moment and is told of changes
  // after, so a change of theme keeps what the person did in the page.
  const [first] = useState(theme);
  const [initialData] = useState(data);
  // The app's colours and fonts, read once: the page gets them as --rp-*.
  const [palette] = useState(appPalette);
  const srcDoc = useMemo(() => reportDocument(text, format, first, initialData, palette), [text, format, first, initialData, palette]);

  // Also on load: a page built again after a switch starts in the first theme.
  const sendAppearance = useCallback(() => {
    const msg: AppMessage = { redpact: "theme", theme, data };
    frame.current?.contentWindow?.postMessage(msg, "*");
  }, [theme, data]);
  useEffect(sendAppearance, [sendAppearance]);

  useEffect(() => {
    const onMessage = (e: MessageEvent) => {
      const win = frame.current?.contentWindow;
      if (!win || e.source !== win) {
        return;
      }
      const msg = e.data as BridgeMessage | null;
      if (msg?.redpact === "open-file" && typeof msg.path === "string") {
        window.location.hash = routeHref({ page: "work", checkout: checkoutId, tab: "changes", file: msg.path });
      }
      // A web link opens only after the person clicked in the page.
      if (msg?.redpact === "open-link" && typeof msg.url === "string" && /^https?:\/\//i.test(msg.url) && clicked()) {
        window.open(msg.url, "_blank", "noopener,noreferrer");
      }
    };
    window.addEventListener("message", onMessage);
    return () => window.removeEventListener("message", onMessage);
  }, [checkoutId]);

  return (
    <div className="artifact-frame">
      <iframe ref={frame} title="Report" sandbox="allow-scripts" srcDoc={srcDoc} onLoad={sendAppearance} />
    </div>
  );
}

// clicked: a click in the page counts for the app too. A browser that cannot
// tell is trusted, as before the page could run scripts.
function clicked(): boolean {
  const activation = (navigator as Navigator & { userActivation?: { isActive: boolean } }).userActivation;
  return activation?.isActive ?? true;
}

// useTheme follows data-theme on the root, which the theme setting keeps.
function useTheme(): string {
  const root = document.documentElement;
  const [theme, setTheme] = useState(root.dataset.theme ?? "light");
  useEffect(() => {
    const observer = new MutationObserver(() => setTheme(root.dataset.theme ?? "light"));
    observer.observe(root, { attributes: true, attributeFilter: ["data-theme"] });
    return () => observer.disconnect();
  }, [root]);
  return theme;
}
