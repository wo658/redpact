import type { ReactNode } from "react";

// LogView shows a test's log, or an excerpt of it, dark in both themes with
// a number before each line. `marked` lines (the failing assertion) are
// tinted and grouped so a screen reader can name them.
export function LogView({
  label,
  lines,
  text,
  first = 1,
  marked,
  markLabel = "Marked lines",
}: {
  label: string;
  // The lines, or text to split into them.
  lines?: string[];
  text?: string;
  // The number of the first line, for an excerpt.
  first?: number;
  // Line numbers, inclusive.
  marked?: { from: number; to: number };
  markLabel?: string;
}) {
  const all = (lines ?? splitLines(text ?? "")).map(stripEscapes);
  const width = String(first + all.length - 1).length;
  // The gutter makes room for the mark only when there is one.
  const gutter = marked ? "  " : "";
  const row = (line: string, n: number, mark: boolean) => (
    <span key={n} className={mark ? "hl" : undefined}>
      <span className="ln">{`${mark ? "› " : gutter}${String(n).padStart(width)} `}</span>
      {line}
      {"\n"}
    </span>
  );
  const out: ReactNode[] = [];
  let group: ReactNode[] = [];
  all.forEach((line, i) => {
    const n = first + i;
    const inMark = marked !== undefined && n >= marked.from && n <= marked.to;
    if (inMark) {
      group.push(row(line, n, true));
      if (n === marked.to || i === all.length - 1) {
        out.push(
          <span key={`mark-${n}`} role="group" aria-label={markLabel}>
            {group}
          </span>,
        );
        group = [];
      }
      return;
    }
    out.push(row(line, n, false));
  });
  return (
    <pre className="log" aria-label={label}>
      {out}
    </pre>
  );
}

// Escape sequences a test runner writes for a terminal: CSI (colors, cursor
// moves) and OSC (titles, links). A log is plain text, so they only show as
// noise like "[32m✓[39m".
// eslint-disable-next-line no-control-regex
const escapes = /\u001b\[[0-?]*[ -/]*[@-~]|\u001b\][^\u0007\u001b]*(?:\u0007|\u001b\\)|\u001b[@-Z\\-_]/g;

function stripEscapes(line: string): string {
  return line.replace(escapes, "");
}

function splitLines(text: string): string[] {
  const lines = text.split("\n");
  return lines.at(-1) === "" ? lines.slice(0, -1) : lines;
}
