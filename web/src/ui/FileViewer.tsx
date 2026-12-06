import { uiCopy } from "./copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Copy } from "lucide-react";
import { copyText } from "./clipboard";
import { useState } from "react";
import { CodeSource, FileIcon, WrapToggle } from "./code";
import { StateMessage } from "./StateMessage";

// FileViewer shows one whole file: a bar with its icon, path, a copy button
// and its line count, then the lines, highlighted and numbered. Null lines
// mean the file is not at that commit. `added` marks lines a change added.
export function FileViewer({ path, lines, added }: { path: string; lines: string[] | null; added?: Set<number> }) {
  const [wrap, setWrap] = useState(true);
  return (
    <section className="viewer" aria-label={`File ${path}`}>
      <div className="viewer-bar">
        <span className="file-label" style={{ flex: "0 1 auto" }}>
          <FileIcon path={path} />
          <code className="ell" title={path}>
            {path}
          </code>
        </span>
        <Button
          color="secondary"
          variant="ghost"
          size="sm"
          uniform
          aria-label={`Copy path ${path}`}
          onClick={() => {
            copyText(path).catch(() => {});
          }}
        >
          <Copy className="icon" aria-hidden="true" />
        </Button>
        {lines && (
          <>
            <span className="t-meta" style={{ marginLeft: "auto", flex: "none" }}>
              {lines.length === 1 ? "1 line" : `${lines.length} lines`}
            </span>
            <WrapToggle wrap={wrap} onChange={setWrap} />
          </>
        )}
      </div>
      {lines ? (
        <CodeSource path={path} lines={lines} added={added} wrap={wrap} />
      ) : (
        <StateMessage title={uiCopy.fileViewer.thisFileIsNotInThisCommit} />
      )}
    </section>
  );
}
