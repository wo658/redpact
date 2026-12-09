import scrollbars from "./scrollbars.css?raw";
import { marked } from "marked";
import type { FileChange, ReportFacts, ReportState } from "../api/types";
import { type Hunk, lineDiff } from "./diff";
import { installBridge } from "./reportBridge";

// reportDocument builds the page a work report is shown in. The page is the
// agent's: it runs its own scripts, in
// a frame with an origin of its own, so it reaches nothing of the app. Like a
// Claude artifact it may load libraries and fonts from a few hosts and send
// nothing out; what could frame other pages, send forms or replace the
// policy is taken out here. Redpact adds its
// bridge, which hands the page the report's data and carries the only
// messages the app takes from it.

export type ReportFormat = "html" | "markdown";

// One changed file, as the page sees it: its hunks rather than whole files.
export interface ReportChange {
  path: string;
  status: FileChange["status"];
  additions: number;
  deletions: number;
  hunks: Hunk[];
}

// ReportData is window.redpact in the page. changes is null when the
// changes could not be read.
export interface ReportData {
  version: number;
  state: ReportState;
  facts: ReportFacts | null;
  changes: ReportChange[] | null;
}

// What a Claude artifact may load: inline code, libraries from a few CDNs and
// Google Fonts. Nothing else, so the page has no way to send what it holds:
// no remote images or media, no fetch.
const SCRIPT_HOSTS = [
  "https://cdnjs.cloudflare.com",
  "https://cdn.jsdelivr.net/npm/",
  "https://cdn.jsdelivr.net/pyodide/",
  "https://cdn.jsdelivr.net/gh/python-visualization/",
  "https://unpkg.com",
  "https://cdn.tailwindcss.com",
  "https://code.jquery.com",
  "https://cdn.plot.ly",
];
export const REPORT_CSP = [
  "default-src 'none'",
  `script-src 'unsafe-inline' 'unsafe-eval' ${SCRIPT_HOSTS.join(" ")}`,
  "style-src 'unsafe-inline' https://fonts.googleapis.com",
  "font-src data: https://fonts.gstatic.com",
  "img-src data: blob:",
  "media-src data: blob:",
].join("; ");

// Elements that frame other pages, send forms, or would replace the policy
// (meta) or where links lead (base). link stays for stylesheets and fonts.
const DROPPED = "iframe, frame, frameset, object, embed, applet, portal, form, meta, base";

// ReportPalette is what the page may build on: the app's colours in each
// theme and its fonts, read from the app as it runs (ui/reportPalette.ts), so
// a page that uses var(--rp-bg) sits on the app's own surface.
export interface ThemeColours {
  bg: string;
  fg: string;
  muted: string;
  line: string;
  soft: string;
  accent: string;
  add: string;
  addBg: string;
  del: string;
  delBg: string;
  warn: string;
  warnBg: string;
}
export interface ReportPalette {
  light: ThemeColours;
  dark: ThemeColours;
  sans: string;
  mono: string;
}

// The colours the page gets when the app's cannot be read, as in tests.
export const FALLBACK_PALETTE: ReportPalette = {
  light: {
    bg: "#ffffff",
    fg: "#1f2328",
    muted: "#59636e",
    line: "#d1d9e0",
    soft: "#f6f8fa",
    accent: "#0969da",
    add: "#1a7f37",
    addBg: "#dafbe1",
    del: "#cf222e",
    delBg: "#ffebe9",
    warn: "#9a6700",
    warnBg: "#fff8c5",
  },
  dark: {
    bg: "#0d1117",
    fg: "#e6edf3",
    muted: "#9198a1",
    line: "#3d444d",
    soft: "#151b23",
    accent: "#4493f8",
    add: "#3fb950",
    addBg: "rgba(46,160,67,.15)",
    del: "#f85149",
    delBg: "rgba(248,81,73,.15)",
    warn: "#d29922",
    warnBg: "rgba(187,128,9,.15)",
  },
  sans: 'system-ui, -apple-system, "Segoe UI", "Apple SD Gothic Neo", "Noto Sans KR", sans-serif',
  mono: 'ui-monospace, "SF Mono", Menlo, monospace',
};

const themeVars = (c: ThemeColours) =>
  `--rp-bg: ${c.bg}; --rp-fg: ${c.fg}; --rp-muted: ${c.muted}; --rp-line: ${c.line}; --rp-soft: ${c.soft}; --rp-accent: ${c.accent}; ` +
  `--rp-add: ${c.add}; --rp-add-bg: ${c.addBg}; --rp-del: ${c.del}; --rp-del-bg: ${c.delBg}; --rp-warn: ${c.warn}; --rp-warn-bg: ${c.warnBg};`;

// The variables in both themes; the bridge switches data-theme without a reload.
const paletteStyle = (p: ReportPalette) => `
:root { color-scheme: light; ${themeVars(p.light)} --rp-sans: ${p.sans}; --rp-mono: ${p.mono}; }
:root[data-theme="dark"] { color-scheme: dark; ${themeVars(p.dark)} }
`;

// <rp-diff>'s look and a quiet start the page builds on, in the colours
// above. Markdown, which brings no styles of its own, also gets a readable
// column (rp-prose).
const BASE_STYLE = `
*, *::before, *::after { box-sizing: border-box; }
[hidden] { display: none !important; }
html { background: var(--rp-bg); }
body { margin: 0; color: var(--rp-fg); font: 16px/1.6 var(--rp-sans); overflow-wrap: anywhere; }
/* An HTML page lays out the pane's width itself; Markdown has no layout,
   so it reads in a centred column. */
body.rp-prose { max-width: 720px; margin-inline: auto; padding: 24px 28px; }
/* Korean may break between any two syllables, which splits words across
   lines; break it between words, as Korean is set in print. */
:lang(ko) { word-break: keep-all; line-break: strict; }
a { color: var(--rp-accent); cursor: pointer; }
code, pre, kbd { font-family: var(--rp-mono); font-size: 0.9em; }
img, svg, video, canvas { max-width: 100%; }
img { height: auto; }
button, input, select, textarea { font: inherit; color: inherit; }
rp-diff { display: block; margin: 0 0 1em; border: 1px solid var(--rp-line); border-radius: 8px; overflow: hidden; font: 12.5px/1.5 var(--rp-mono); }
rp-diff .rp-diff-file { display: block; padding: 6px 10px; background: var(--rp-soft); border-bottom: 1px solid var(--rp-line); color: var(--rp-fg); text-decoration: none; }
rp-diff .rp-diff-file:hover { color: var(--rp-accent); }
rp-diff .rp-diff-none { margin: 0; padding: 8px 10px; color: var(--rp-muted); }
rp-diff table { border-collapse: collapse; width: 100%; }
rp-diff td { padding: 0 8px; border: 0; vertical-align: top; }
rp-diff td:not(.rp-code) { width: 1%; white-space: nowrap; color: var(--rp-muted); text-align: right; user-select: none; }
rp-diff .rp-code { white-space: pre-wrap; }
rp-diff .rp-add { background: var(--rp-add-bg); } rp-diff .rp-del { background: var(--rp-del-bg); }
rp-diff .rp-gap td { color: var(--rp-muted); text-align: center; background: var(--rp-soft); }
.rp-prose h1, .rp-prose h2, .rp-prose h3, .rp-prose h4 { line-height: 1.3; margin: 1.4em 0 0.5em; }
.rp-prose h1 { font-size: 1.6em; } .rp-prose h2 { font-size: 1.3em; } .rp-prose h3 { font-size: 1.1em; }
.rp-prose > :first-child { margin-top: 0; }
.rp-prose p, .rp-prose ul, .rp-prose ol, .rp-prose table, .rp-prose pre, .rp-prose blockquote { margin: 0 0 1em; }
.rp-prose code { background: var(--rp-soft); padding: 0.1em 0.3em; border-radius: 4px; }
.rp-prose pre { background: var(--rp-soft); padding: 12px; border-radius: 8px; overflow-x: auto; }
.rp-prose pre code { background: none; padding: 0; }
.rp-prose table { border-collapse: collapse; display: block; max-width: 100%; overflow-x: auto; }
.rp-prose th, .rp-prose td { border: 1px solid var(--rp-line); padding: 6px 10px; text-align: left; vertical-align: top; }
.rp-prose th { background: var(--rp-soft); }
.rp-prose blockquote { border-left: 3px solid var(--rp-line); padding-left: 12px; color: var(--rp-muted); }
.rp-prose hr { border: 0; border-top: 1px solid var(--rp-line); margin: 1.5em 0; }
/* The frame can be as wide as the window: prose keeps a line one can read,
   while tables, code and images use the whole width. */
.rp-prose h1, .rp-prose h2, .rp-prose h3, .rp-prose h4, .rp-prose p, .rp-prose ul, .rp-prose ol, .rp-prose blockquote { max-width: 80ch; }
`;

// reportChanges turns the worktree's changed files into what the page sees.
export function reportChanges(files: FileChange[]): ReportChange[] {
  return files.map((f) => {
    const hunks = lineDiff(f.old, f.new);
    const count = (kind: "add" | "del") => hunks.reduce((n, h) => n + h.lines.filter((l) => l.kind === kind).length, 0);
    return { path: f.path, status: f.status, additions: count("add"), deletions: count("del"), hunks };
  });
}

// pageLanguage is the language the page says it is in; a page that says
// none but is written in Hangul is taken as Korean, so Markdown, which
// cannot say, still breaks Korean well.
function pageLanguage(page: Document, text: string): string {
  const said = page.documentElement.getAttribute("lang")?.trim();
  if (said) {
    return said;
  }
  return /[\uAC00-\uD7A3]/.test(text) ? "ko" : "";
}

export function reportDocument(
  text: string,
  format: ReportFormat,
  theme: string,
  data: ReportData,
  palette: ReportPalette = FALLBACK_PALETTE,
): string {
  const body = format === "markdown" ? marked.parse(text, { async: false, gfm: true }) : text;
  const agent = new DOMParser().parseFromString(body, "text/html");
  for (const el of agent.querySelectorAll(DROPPED)) {
    el.remove();
  }

  const out = document.implementation.createHTMLDocument("");
  const lang = pageLanguage(agent, text);
  if (lang) {
    out.documentElement.lang = lang;
  }
  const dir = agent.documentElement.getAttribute("dir");
  if (dir) {
    out.documentElement.dir = dir;
  }
  out.documentElement.dataset.theme = theme === "dark" ? "dark" : "light";
  const head = out.head;
  // A policy in the agent's page could only narrow this one, and it is
  // dropped above anyway.
  const csp = out.createElement("meta");
  csp.httpEquiv = "Content-Security-Policy";
  csp.content = REPORT_CSP;
  head.prepend(csp);
  const charset = out.createElement("meta");
  charset.setAttribute("charset", "utf-8");
  head.append(charset);
  const style = out.createElement("style");
  style.dataset.redpact = "";
  style.textContent = paletteStyle(palette) + BASE_STYLE + "\n:root { --scroll-thumb-ink: var(--rp-fg); }\n" + scrollbars;
  head.append(style);
  // The bridge runs before any of the page's scripts, so window.redpact is
  // there when they start. < is escaped so the data cannot end the script.
  const bridge = out.createElement("script");
  bridge.dataset.redpact = "";
  bridge.textContent = `(${installBridge.toString()})(window, ${JSON.stringify(data).replace(/</g, "\\u003c")});`;
  head.append(bridge);
  // The agent's head comes after Redpact's, so its styles win.
  for (const node of agent.head.childNodes) {
    head.append(out.importNode(node, true));
  }
  for (const attr of agent.body.attributes) {
    out.body.setAttribute(attr.name, attr.value);
  }
  if (format === "markdown") {
    out.body.classList.add("rp-prose");
  }
  for (const node of agent.body.childNodes) {
    out.body.append(out.importNode(node, true));
  }
  return "<!doctype html>" + out.documentElement.outerHTML;
}
