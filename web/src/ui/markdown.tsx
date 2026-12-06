import { type Token, type Tokens, marked } from "marked";
import { type ReactNode, useMemo } from "react";

// Markdown shows text an agent wrote, such as an Ask answer. It builds React
// elements from marked's tokens and never sets HTML, so raw HTML in the text
// shows as text, images show as their alt text and only web links link.
export function Markdown({ text, className }: { text: string; className?: string }) {
  const tokens = useMemo(() => marked.lexer(text, { gfm: true }), [text]);
  return <div className={className ? `md ${className}` : "md"}>{blocks(tokens)}</div>;
}

function blocks(tokens: Token[]): ReactNode[] {
  return tokens.map((t, i) => block(t as Tokens.Generic, i));
}

function block(t: Tokens.Generic, key: number): ReactNode {
  switch (t.type) {
    case "space":
    case "hr":
      return t.type === "hr" ? <hr key={key} /> : null;
    case "heading": {
      const H = `h${Math.min(Math.max(t.depth as number, 1), 6)}` as "h1";
      return <H key={key}>{inline(t.tokens)}</H>;
    }
    case "paragraph":
      return <p key={key}>{inline(t.tokens)}</p>;
    case "code":
      return (
        <pre key={key}>
          <code>{t.text}</code>
        </pre>
      );
    case "blockquote":
      return <blockquote key={key}>{blocks(t.tokens ?? [])}</blockquote>;
    case "list": {
      const list = t as Tokens.List;
      const items = list.items.map((item, i) => <li key={i}>{listItem(item)}</li>);
      return list.ordered ? (
        <ol key={key} start={typeof list.start === "number" && list.start !== 1 ? list.start : undefined}>
          {items}
        </ol>
      ) : (
        <ul key={key}>{items}</ul>
      );
    }
    case "table": {
      const table = t as Tokens.Table;
      return (
        <div key={key} className="md-table">
          <table>
            <thead>
              <tr>
                {table.header.map((c, i) => (
                  <th key={i}>{inline(c.tokens)}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {table.rows.map((row, r) => (
                <tr key={r}>
                  {row.map((c, i) => (
                    <td key={i}>{inline(c.tokens)}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
    }
    case "text":
      return <p key={key}>{t.tokens ? inline(t.tokens) : t.text}</p>;
    default:
      // html and anything marked adds later: the source, as text.
      return <p key={key}>{t.raw}</p>;
  }
}

// listItem keeps a tight item's text inline rather than in a paragraph.
function listItem(item: Tokens.ListItem): ReactNode {
  if (item.loose) {
    return blocks(item.tokens);
  }
  return item.tokens.map((t, i) => {
    const g = t as Tokens.Generic;
    return g.type === "text" ? <span key={i}>{g.tokens ? inline(g.tokens) : g.text}</span> : block(g, i);
  });
}

function inline(tokens: Token[] | undefined): ReactNode[] {
  return (tokens ?? []).map((t, i) => span(t as Tokens.Generic, i));
}

function span(t: Tokens.Generic, key: number): ReactNode {
  switch (t.type) {
    case "text":
      return t.tokens ? <span key={key}>{inline(t.tokens)}</span> : t.text;
    case "escape":
      return t.text;
    case "strong":
      return <strong key={key}>{inline(t.tokens)}</strong>;
    case "em":
      return <em key={key}>{inline(t.tokens)}</em>;
    case "del":
      return <del key={key}>{inline(t.tokens)}</del>;
    case "codespan":
      return <code key={key}>{t.text}</code>;
    case "br":
      return <br key={key} />;
    case "link":
      return webLink(t.href) ? (
        <a key={key} href={t.href} target="_blank" rel="noopener noreferrer">
          {inline(t.tokens)}
        </a>
      ) : (
        <span key={key}>{inline(t.tokens)}</span>
      );
    case "image":
      return t.text;
    default:
      return t.raw;
  }
}

const webLink = (href: string) => /^(https?:|mailto:)/i.test(href);
