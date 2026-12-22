import { LineCounts } from "./line-counts";
import { useMemo, useState } from "react";
import { diffArrays } from "diff";
import { SourceLine, useSyntax, useIdentifier } from "./source-code";
import { FileIcon } from "./file-icon";
import { ImageDiff } from "./image-diff";
import { ChevronRight } from "lucide-react";
import type { FileStat, FileChange } from "@/api/generated/git";
import { Button } from "@/components/ui/button";

function compare(file: FileChange) {
  if ((!file.old && file.status !== "added") || (!file.new && file.status !== "deleted")) {
    return null;
  }
  const old = file.old ?? [],
    next = file.new ?? [];
  // Bound synchronous work on large generated files.
  if (old.length + next.length > 30000) {
    return null;
  }
  let before = 1,
    after = 1;
  return diffArrays(old, next, { maxEditLength: 1500 })?.map((chunk) => {
    const result = { ...chunk, before, after };
    if (!chunk.added) {
      before += chunk.count;
    }
    if (!chunk.removed) {
      after += chunk.count;
    }
    return result;
  });
}

// File header adapted from Circle's DiffView (MIT, licenses/circle.txt).
export function FileDiff({
  file,
  initial,
  wrap = false,
  stat,
  imageSource,
}: {
  file: FileChange;
  initial: boolean;
  wrap?: boolean;
  stat?: FileStat;
  imageSource?: (blob: string) => string;
}) {
  const [open, setOpen] = useState(initial);
  const [full, setFull] = useState(false);
  const chunks = useMemo(() => (open ? compare(file) : null), [open, file]);

  const before = useSyntax(file.path, chunks ? file.old : null);
  const after = useSyntax(file.path, chunks ? file.new : null);
  const { word, track } = useIdentifier();
  const [line, setLine] = useState("");
  return (
    <section className="source-code @container overflow-hidden rounded-lg border bg-card">
      <div className="flex flex-wrap items-center gap-2 bg-background px-3 py-2">
        <button
          type="button"
          className="flex min-w-0 flex-1 items-center gap-2 text-left text-xs font-medium"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          <ChevronRight className={open ? "size-3.5 shrink-0 rotate-90" : "size-3.5 shrink-0"} />
          <FileIcon path={file.path} />
          <span className="truncate" title={file.path}>
            {file.path}
          </span>
        </button>
        {stat && <LineCounts stat={stat} />}
        {chunks?.some((c) => !c.added && !c.removed && c.count > 6) && (
          <Button size="xs" variant="ghost" onClick={() => setFull(!full)}>
            {full ? "Hide context" : "Show full file"}
          </Button>
        )}
      </div>
      {open &&
        (imageSource && (file.oldImage || file.newImage) ? (
          <ImageDiff file={file} source={imageSource} />
        ) : !chunks ? (
          <p className="border-t p-3 text-muted-foreground">Preview unavailable for binary or large changes.</p>
        ) : (
          <div onDoubleClick={track} className={`border-t font-mono text-xs leading-5 ${wrap ? "" : "overflow-x-auto"}`}>
            <div className={wrap ? "[&_span]:shrink-0" : "min-w-max"}>
              {chunks.map((chunk) => {
                const Tag = chunk.added ? "ins" : chunk.removed ? "del" : "div";
                const skip = !full && !chunk.added && !chunk.removed && chunk.count > 6;
                const lines = skip ? [0, 1, 2, -1, chunk.count - 3, chunk.count - 2, chunk.count - 1] : chunk.value.map((_, i) => i);
                return (
                  <Tag
                    key={chunk.before + chunk.after}
                    className={"block no-underline " + (chunk.added ? "bg-success/10" : chunk.removed ? "bg-danger-surface" : "")}
                  >
                    {lines.map((i) =>
                      i === -1 ? (
                        <button
                          key={i}
                          className="block w-full bg-muted px-4 text-left text-muted-foreground hover:text-foreground"
                          onClick={() => setFull(true)}
                        >
                          Show {chunk.count - 6} unchanged lines
                        </button>
                      ) : (
                        <div
                          key={i}
                          className={line === chunk.before + ":" + chunk.after + ":" + i ? "flex bg-primary/15" : "flex hover:bg-primary/5"}
                        >
                          <button
                            type="button"
                            aria-label={(chunk.removed ? "Old line " : "Line ") + ((chunk.removed ? chunk.before : chunk.after) + i)}
                            aria-pressed={line === chunk.before + ":" + chunk.after + ":" + i}
                            onClick={() => {
                              const id = chunk.before + ":" + chunk.after + ":" + i;
                              setLine(line === id ? "" : id);
                            }}
                            className="flex shrink-0 cursor-pointer text-right text-muted-foreground select-none aria-pressed:text-primary"
                          >
                            <span className="w-10 border-r border-border/40 pr-2">{chunk.added ? "" : chunk.before + i}</span>
                            <span className="w-10 border-r border-border/40 pr-2">{chunk.removed ? "" : chunk.after + i}</span>
                          </button>
                          <span className="w-6 pl-2 select-none">{chunk.added ? "+" : chunk.removed ? "−" : " "}</span>
                          <code className={wrap ? "min-w-0 pr-2 whitespace-pre-wrap wrap-anywhere" : "pr-5 whitespace-pre"}>
                            <SourceLine
                              word={word}
                              text={chunk.value[i]}
                              tokens={chunk.removed ? before?.[chunk.before + i - 1] : after?.[chunk.after + i - 1]}
                            />
                          </code>
                        </div>
                      ),
                    )}
                  </Tag>
                );
              })}
            </div>
          </div>
        ))}
    </section>
  );
}
