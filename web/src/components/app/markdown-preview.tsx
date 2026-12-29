import { useMemo } from "react";
import Markdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import { SourceLine, useSyntax } from "./source-code";

export function isMarkdown(path: string) {
  return /\.(md|markdown)$/i.test(path);
}

function CodeBlock({ text, language = "" }: { text: string; language?: string }) {
  const lines = useMemo(() => text.replace(/\n$/, "").split("\n"), [text]);
  const syntax = useSyntax("code." + language, lines);
  return (
    <pre tabIndex={0} className="source-code overflow-auto rounded-md bg-muted p-3 font-mono text-xs leading-5">
      <code>
        {lines.map((line, i) => (
          <span key={i} className="block min-h-5">
            <SourceLine text={line} tokens={syntax?.[i]} />
          </span>
        ))}
      </code>
    </pre>
  );
}

const components: Components = {
  // A repository's file must not make the reader's browser call another host.
  img: ({ alt, src }) => <span className="text-muted-foreground">[{alt || src || "image"}]</span>,
  // Links inside the repository have no address in this app.
  a: ({ href, children }) =>
    href && /^(https?:|mailto:)/i.test(href) ? (
      <a href={href} rel="noreferrer" target="_blank" className="text-primary underline">
        {children}
      </a>
    ) : (
      <span>{children}</span>
    ),
  pre: ({ node }) => {
    const code = node?.children[0];
    if (code?.type !== "element") {
      return null;
    }
    const text = code.children.map((child) => (child.type === "text" ? child.value : "")).join("");
    const names = code.properties.className;
    const name = Array.isArray(names) ? String(names[0]) : "";
    return <CodeBlock text={text} language={name.replace("language-", "")} />;
  },
  code: ({ children }) => <code className="rounded bg-muted px-1 py-0.5 font-mono text-[0.85em]">{children}</code>,
  table: ({ children }) => (
    <div tabIndex={0} className="overflow-auto">
      <table>{children}</table>
    </div>
  ),
};

// HTML in the file stays text: only a sandboxed frame may show it as a page.
export function MarkdownPreview({ lines }: { lines: string[] }) {
  const text = lines.join("\n");
  const matter = text.match(/^---\n([\s\S]*?)\n---(?:\n|$)/);
  return (
    <div className="markdown-preview max-w-prose p-4 text-sm leading-6 wrap-anywhere">
      {matter && <CodeBlock text={matter[1]} language="yaml" />}
      <Markdown remarkPlugins={[remarkGfm]} components={components}>
        {matter ? text.slice(matter[0].length) : text}
      </Markdown>
    </div>
  );
}
