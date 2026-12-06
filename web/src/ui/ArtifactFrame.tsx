import { ButtonLink } from "@openai/apps-sdk-ui/components/Button";
import { ExternalLink } from "lucide-react";
import type { ReactNode } from "react";

// ArtifactFrame shows an agent-written HTML page (a work report, the infra
// diagram) the way a Claude artifact is shown: a thin bar, then the page edge
// to edge in a sandboxed frame. The page brings its own styles; the sandbox
// lets it run no script and reach nothing of the app.
export function ArtifactFrame({
  title,
  src,
  srcDoc,
  meta,
  tools,
  height,
  sandbox = "",
}: {
  // Names the frame and the region for screen readers.
  title: string;
  // The page's own address; it also opens in a new window.
  src?: string;
  srcDoc?: string;
  // The bar's left side: when, which version.
  meta?: ReactNode;
  // Buttons before Open in a new window.
  tools?: ReactNode;
  // The frame's height; without one it fills the section.
  height?: number | string;
  sandbox?: string;
}) {
  return (
    <section className="artifact" aria-label={title}>
      <div className="artifact-bar">
        {meta}
        <span className="artifact-tools">
          {tools}
          {src && (
            <ButtonLink
              href={src}
              target="_blank"
              rel="noopener noreferrer"
              color="secondary"
              variant="ghost"
              size="sm"
              aria-label="Open in a new window"
              external
            >
              <ExternalLink className="icon" aria-hidden="true" />
            </ButtonLink>
          )}
        </span>
      </div>
      <div className="artifact-frame" style={height === undefined ? undefined : { height, flex: "none" }}>
        <iframe sandbox={sandbox} title={title} src={src} srcDoc={srcDoc} />
      </div>
    </section>
  );
}
