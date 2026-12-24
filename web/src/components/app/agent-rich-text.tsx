// Adapted from ln-dev7/circle, components/common/agent/agent-conversation and
// components/common/issues/details/content-blocks (MIT, licenses/circle.txt).
import { Fragment, type ReactNode } from "react";

function InlineText({ text }: { text: string }) {
  return text.split(/(`[^`]+`|\*\*[^*]+\*\*)/g).map((part, index) => {
    if (index % 2 === 0) {
      return <Fragment key={index}>{part}</Fragment>;
    }
    if (part.startsWith("`")) {
      return (
        <code key={index} className="rounded bg-accent px-1 py-0.5 font-mono text-[0.85em]">
          {part.slice(1, -1)}
        </code>
      );
    }
    return (
      <strong key={index} className="font-semibold">
        {part.slice(2, -2)}
      </strong>
    );
  });
}

// AgentRichText shows the little Markdown agents answer with. Anything else,
// HTML included, stays text.
export function AgentRichText({ content }: { content: string }) {
  const lines = content.split("\n");
  const blocks: ReactNode[] = [];
  for (let i = 0; i < lines.length; i++) {
    const key = i;
    const line = lines[i].trim();
    if (line.startsWith("```")) {
      const start = i + 1;
      do {
        i++;
      } while (i < lines.length && !lines[i].trim().startsWith("```"));
      blocks.push(
        <pre key={key} tabIndex={0} className="my-1 overflow-x-auto rounded-lg border bg-accent/40 p-3 font-mono text-xs leading-5">
          <code>{lines.slice(start, i).join("\n")}</code>
        </pre>,
      );
      continue;
    }
    blocks.push(<Line key={key} text={line} />);
  }
  return <div className="flex min-w-0 flex-col gap-1 text-sm leading-relaxed whitespace-normal wrap-anywhere">{blocks}</div>;
}

function Line({ text }: { text: string }) {
  if (!text) {
    return <span className="h-1" />;
  }
  if (text.startsWith("> ")) {
    return (
      <blockquote className="border-l-2 border-muted-foreground/40 pl-3">
        <InlineText text={text.slice(2)} />
      </blockquote>
    );
  }
  const numbered = text.match(/^(\d+)\.\s(.*)$/);
  if (numbered) {
    return (
      <span className="flex gap-2 pl-1">
        <span className="min-w-4 shrink-0 text-muted-foreground">{numbered[1]}.</span>
        <span className="min-w-0">
          <InlineText text={numbered[2]} />
        </span>
      </span>
    );
  }
  if (text.startsWith("- ")) {
    return (
      <span className="flex gap-2 pl-1">
        <span className="mt-[9px] size-1 shrink-0 rounded-full bg-muted-foreground" />
        <span className="min-w-0">
          <InlineText text={text.slice(2)} />
        </span>
      </span>
    );
  }
  const heading = text.match(/^#{1,6}\s+(.+)$/);
  return (
    <p className={heading ? "font-semibold" : undefined}>
      <InlineText text={heading ? heading[1] : text} />
    </p>
  );
}
