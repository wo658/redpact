import { useCallback, useLayoutEffect, useRef, useState } from "react";
import { Maximize2, Minimize2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { diffArrays } from "diff";
import type { Changes, FileChange } from "@/api/generated/git";
import type { View } from "@/api/generated/report";
import { useResource, type Read } from "./resource";
import type { Tree } from "./navigation";

const csp =
  "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; font-src data:; base-uri 'none'; form-action 'none'; frame-src 'none'";

// Keep the report's bridge local to its opaque origin. Never pass a transport or a checkout path.
const bridge = `
window.addEventListener("message", event => {
 if(event.source !== parent || event.data?.redpact !== "report-theme") return;
 document.documentElement.dataset.theme = event.data.theme;
 document.getElementById("rp-theme").textContent = event.data.css;
});
document.addEventListener("DOMContentLoaded", () => {
 const observer = new ResizeObserver(() => {
   parent.postMessage({redpact:"report-height",height:document.body.getBoundingClientRect().height},"*");
 });
 observer.observe(document.body);
});
window.redpact.openFile = path => parent.postMessage({redpact:"open-file",path},"*");
document.addEventListener("click", event => {
 const link=event.target.closest("a,[data-file]");
 if(!link) return;
 event.preventDefault();
 const href=link.getAttribute("href") || "";
 if(link.dataset.file) window.redpact.openFile(link.dataset.file);
 else if(href.startsWith("redpact:changes/")) window.redpact.openFile(decodeURIComponent(href.slice("redpact:changes/".length)));
});
`;

function reportTheme() {
  const palette = window.getComputedStyle(document.documentElement);
  const vars = Object.entries({
    bg: "background",
    fg: "foreground",
    line: "border",
    muted: "muted-foreground",
    accent: "primary",
    soft: "muted",
    add: "success",
    del: "destructive",
    "del-bg": "danger-surface",
    warn: "destructive",
    "warn-bg": "danger-surface",
  })
    .map(([key, token]) => "--rp-" + key + ":" + palette.getPropertyValue("--" + token) + ";")
    .join("");
  const theme = document.documentElement.classList.contains("dark") ? "dark" : "light";
  return { theme, css: `:root{color-scheme:${theme};${vars}}` };
}

const styles = `
:root{--rp-sans:"Inter Variable",system-ui,sans-serif;--rp-mono:ui-monospace,monospace;--rp-add-bg:color-mix(in srgb,var(--rp-add) 10%,transparent)}
html,body{margin:0!important;padding:0!important;background:transparent!important;height:auto!important;min-height:0!important}
body{display:flow-root;color:var(--rp-fg);font:15px/1.6 var(--rp-sans);overflow-wrap:anywhere}
:where(body>:first-child){margin-block-start:0}
:where(body>:last-child){margin-block-end:0}
:where(h1,h2,h3){font-size:1.1em;line-height:1.4;font-weight:600}
:where(img,svg,video){max-width:100%}
:where(pre){overflow-x:auto}
:where(pre,code){font-family:var(--rp-mono)}
:where(a,[data-file],summary){color:var(--rp-accent);cursor:pointer}
:where(button[data-file]){font:inherit;border:none;background:none;padding:0}
:where(:lang(ko)){word-break:keep-all}
`;

function change(file: FileChange) {
  const before = file.old ?? [],
    after = file.new ?? [];
  if ((!file.old && file.status !== "added") || (!file.new && file.status !== "deleted") || before.length + after.length > 30000) {
    return null;
  }
  const chunks = diffArrays(before, after, { maxEditLength: 1500 });
  if (!chunks) {
    return null;
  }
  let oldNo = 1,
    newNo = 1;
  const lines = chunks.flatMap((chunk) =>
    chunk.value.map((text) => {
      if (chunk.added) {
        return { kind: "add", newNo: newNo++, text };
      }
      if (chunk.removed) {
        return { kind: "del", oldNo: oldNo++, text };
      }
      return { kind: "ctx", newNo: newNo++, oldNo: oldNo++, text };
    }),
  );
  return {
    path: file.path,
    status: file.status,
    additions: lines.length - before.length,
    deletions: lines.length - after.length,
    hunks: [{ oldStart: 1, newStart: 1, lines }],
  };
}

// heights remembers how tall each report was, so opening it again does not show
// it clipped until the frame has measured itself.
const heights = new Map<string, string>();

async function noChanges() {
  return null;
}
export function ReportDocument({
  text,
  version,
  state,
  facts,
  tree,
  read,
  open,
}: {
  text: string;
  version: number;
  state?: View["state"];
  facts: Pick<View["facts"], "files" | "commits">;
  tree: Tree;
  read?: Read;
  open: (name: "Diff", path: string) => void;
}) {
  const id = tree.checkoutId + "@" + version;
  const frame = useRef<HTMLIFrameElement>(null);
  const result = useResource<Changes>(
    read ?? noChanges,
    read ? "checkouts/" + encodeURIComponent(tree.checkoutId) + "/changes" : "",
    version,
  );
  const files = result.failed ? undefined : result.data?.files;
  const section = useRef<HTMLElement>(null);
  const [expanded, setExpanded] = useState(false);
  const [initialTheme] = useState(reportTheme);
  const syncTheme = useCallback(() => {
    frame.current?.contentWindow?.postMessage({ redpact: "report-theme", ...reportTheme() }, "*");
  }, []);
  useLayoutEffect(() => {
    function fullscreenChanged() {
      setExpanded(!!section.current && document.fullscreenElement === section.current);
    }
    const observer = new MutationObserver(syncTheme);
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] });
    document.addEventListener("fullscreenchange", fullscreenChanged);
    return () => {
      observer.disconnect();
      document.removeEventListener("fullscreenchange", fullscreenChanged);
    };
  }, [syncTheme]);
  useLayoutEffect(() => {
    function onMessage(event: MessageEvent) {
      if (!frame.current?.contentWindow || event.source !== frame.current.contentWindow || event.origin !== "null") {
        return;
      }
      if (event.data?.redpact === "report-height") {
        const height = event.data.height;
        if (Number.isFinite(height) && height > 0) {
          // Bound legacy reports whose content grows with the viewport.
          frame.current.style.height = Math.min(Math.ceil(height), 50000) + "px";
          heights.set(id, frame.current.style.height);
        }
        return;
      }
      if (event.data?.redpact !== "open-file") {
        return;
      }
      const path = event.data.path;
      if (typeof path === "string" && (files ?? tree.files)?.some((item) => item.path === path)) {
        open("Diff", path);
      }
    }
    window.addEventListener("message", onMessage);
    return () => window.removeEventListener("message", onMessage);
  }, [id, files, open, tree.files]);
  // A new document reloads the frame, which blanks the report and loses the
  // reader's place. The state and facts move on while a merge runs, so a
  // version keeps the document it was opened with.
  const [shown, setShown] = useState<{ id: string; text: string; srcDoc: string }>();
  let srcDoc = shown?.id === id && shown.text === text ? shown.srcDoc : undefined;
  if (srcDoc === undefined) {
    if (result.loading) {
      return <p>Loading report…</p>;
    }
    const changes = files?.map(change);
    const data = JSON.stringify({ version, state, facts, changes: changes && !changes.includes(null) ? changes : null }).replaceAll(
      "<",
      "\\u003c",
    );
    srcDoc = `<!doctype html><html data-theme="${initialTheme.theme}"><meta http-equiv="Content-Security-Policy" content="${csp}"><style id="rp-theme">${initialTheme.css}</style><style>${styles}</style><script>window.redpact=${data};${bridge}</script>${text}`;
    setShown({ id, text, srcDoc });
  }
  const label = expanded ? "Restore report" : "Expand report";
  return (
    <section ref={section} className={expanded ? "overflow-y-auto bg-background px-8 pb-8" : "min-w-0"}>
      <div
        className={`mb-2 flex items-center justify-between text-sm font-medium text-muted-foreground ${expanded ? "sticky top-0 z-10 bg-background py-3" : ""}`}
      >
        <h2>Description</h2>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={label}
          title={label}
          onClick={() => (expanded ? document.exitFullscreen() : section.current?.requestFullscreen())}
        >
          {expanded ? <Minimize2 /> : <Maximize2 />}
        </Button>
      </div>
      <iframe
        ref={frame}
        title="Work report"
        sandbox="allow-scripts"
        referrerPolicy="no-referrer"
        className="block w-full border-0"
        style={{ height: heights.get(id) }}
        onLoad={syncTheme}
        srcDoc={srcDoc}
      />
    </section>
  );
}
