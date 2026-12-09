---
name: redpact-report
description: How to make a Redpact work report's HTML page the way Claude makes an artifact - what the page is for, a plan, the picture, colour, type, layout, building it not to break, light and dark - so a person understands the work quickly.
---

# Making a report page

`redpact guide` says what a work report holds and what Redpact gives the
page. This guide says how to make the page, and it follows how Claude
makes an artifact: decide what the reader needs, plan the page in six
lines, carry it with one picture, and build it so it holds at every width.

If your session has Claude's own artifact guide (the `guide` tool of
Claude's artifacts, topic `design`), read it and make the page by it, as
you would an artifact. This guide is the same logic for a report; where the
two differ on what the page can load, link or call, this guide and
`redpact guide` win, because the page runs in Redpact, not on claude.ai.

## Who decides

1. What the person asked for in this conversation.
2. The style file that `report.style` names, if one is set. It wins over
   the rest of this guide on every point it covers.
3. The repository's own design system (`DESIGN.md`, design tokens), when
   the work is about the repository's UI.
4. This guide.

There is no house style. Each page takes the look its work calls for.

## What the page is for

The Diff tab already shows the diff, and Redpact shows the verdict, the
commits and the changed files beside the page. The page does what they
cannot: it makes the work easy to understand for a person who did not do
it, so they can decide in a few minutes whether it goes in.

Write for that person:

- **What was asked and what is now true**, in a sentence or two, as the
  title and the line under it.
- **How it works now**, with the one picture that makes it click: the
  mechanism, the flow, the screen, the numbers. The reader should see it
  rather than assemble it from prose.
- **What was decided**, each choice beside the alternative it beat, and
  why.
- **What to check by hand**, as a short list the reader can tick.
- **What is left**: risks, what you could not verify, follow-ups. Mark it
  so it stands out.

Do not put code diffs in the page; the reader reads them in the Changes
tab. Link a file there with `data-file` when the text names it. Do not restate the verdict, the
commit list or the file list. Cut every sentence that does not help the
reader decide.

## The plan

Before writing, open the page's `<style>` with a six-line comment and
build to it:

```css
/* VOICE   work: dense, exact, calm
   IDEA    the real thing from this work's world the page behaves like
   PICTURE the one large custom graphic and what it shows
   COLOUR  ground, ink, two or three working colours
   TYPE    a display face and a text face
   LAYOUT  how the page uses a wide pane, beside Ask, and under 600px */
```

- **VOICE.** A report is work shown to colleagues: hold it to the standard
  of a good newspaper's graphics desk. The finding is the title, the
  figures that matter are on the first screen, charts take their true form
  with no props, then calm text under headings that each state their
  section's point ("Refunds no longer post twice", not "Refunds").
- **IDEA.** Ask what this work would be if someone had printed or built it
  for its readers: a migration is a ledger of rows moved, a retry policy a
  timetable, a new screen the screen itself, a protocol change a sequence
  of messages. Borrow that thing's shape. It must come from this work; a
  metaphor never replaces showing the real thing.
- **PICTURE.** One custom graphic, a third to a half of the first screen,
  that fills its box without pushing the conclusion off that screen. Pick
  the form the work calls for:

  | The work | Picture |
  |---|---|
  | a screen or UI | the screen itself, drawn in HTML and CSS, before and after behind a switch |
  | an API, CLI or output | a request and its response, or a command and its output, as they are now |
  | a behaviour or flow | the route through the system, the new or changed step marked, each arrow labelled with what it does |
  | state handling | the states and their transitions, the changed ones marked |
  | a bug fix | the case that broke, as it went and as it goes now |
  | structure or a refactor | which parts depend on which, before and after |
  | a data model | the tables or entities, added and removed fields marked |
  | performance or data | a chart of the numbers, the claim in its title |
  | a choice between options | the options side by side, the difference between them drawn |

  Each section below may have its own small graphic where prose would
  describe a sequence, a structure or a quantity.
- **COLOUR.** If the work has colours of its own (the product's UI, a
  brand in the repository), they lead. Otherwise commit: one dominant
  colour, one support, one sharp accent on what changed or must be read
  now; neutrals lean toward the dominant hue. Text is plainly dark on
  light or light on dark.
- **TYPE.** Four sizes at most. Titles 28 to 44px, `line-height` about
  1.1, `text-wrap: balance`; body 15 to 17px, each paragraph in lines
  under 70 characters (a limit on paragraphs, not on the page); nothing
  under 12px, and 13px or more for Hangul and Han. Labels in sentence
  case. Monospace only for code, paths and commands.
- **LAYOUT.** The page is a wide screen, not a sheet of paper. The report
  pane is usually as wide as the window, about 700px when the reader opens
  the Ask panel beside it, and the page can open full screen. Use the
  width: bands of colour run edge to edge, content sits in up to about
  1240px with a side gutter of at least 16px (Redpact adds none), and no
  section is a narrow column beside empty space; put text
  beside its graphic or in columns. The first screen is one balanced
  composition: title, conclusion and picture, with no holes. At about
  700px keep two columns where they fit; below about 600px stack title,
  picture, then the rest. Avoid the reflex of title left and picture
  right; a modest title over a full-width picture usually reads better
  here.

## Substance

A striking page that says less than a plain one loses. Cover the work at
an expert's depth: the numbers that matter and what they mean, the case
that makes the mechanism click, the real terms of the field. Check every
claim against the code and the test results. Use the real names, values
and outputs from the work, never invented ones; when a figure is an
example, say so once in a small line. Everything the reader needs is
visible at load; only long reference material folds into `<details>`.
Tabs, switches and sliders are welcome when they let the reader see one
thing at a time, and every control drives what it sits beside.

## Build it not to break

You may not see the page, so build it so it cannot break:

- Draw charts and diagrams at their real pixel size: measure the box
  (`clientWidth`, `clientHeight`), draw into an inline `<svg>`, and redraw
  from a named `ResizeObserver` when the pane changes. Under 520px drop
  alternate ticks, shorten labels or turn the layout vertical. A drawing
  scaled by its `viewBox` shrinks its text with the pane, below 8px in a
  narrow one: keep words out of it, or draw at real size.
- Bars, meters and timelines are simplest as HTML rows with a `%` width;
  keep SVG for flows, curves and networks.
- Every label has clear space of its own, with no line or shape over it.
  A diagram names its main parts on the drawing; longer words go in HTML
  beside it, and a `<figcaption>` states what the figure shows.
- Nothing widens a 360px pane: `min-width: 0` on grid and flex children,
  `minmax(0, 1fr)` tracks, rows that wrap, `clamp()` on big figures,
  `overflow-wrap: anywhere` on long paths. Tables, code and wide diagrams
  sit in their own `overflow-x: auto` wrapper.
- Numbers in columns align right with `tabular-nums`; short figures,
  times and units never wrap.
- Status is a word and a shape, never colour alone: "✓ passes",
  "✕ fails".
- Controls: 44px targets, visible focus, usable by keyboard. One
  purposeful motion at most, off under `prefers-reduced-motion`.
- One script error blanks every graphic: put your script last in `<body>`,
  wrap it in `{ }`, declare before use, and keep fixed text in the HTML,
  not in strings. Values from `window.redpact` are text: set them with
  `textContent`, or escape them before they join an HTML or SVG string.
- Say the page's language on `<html lang="ko">`. Redpact breaks Korean
  between words (`word-break: keep-all`) on a page in Korean, as print
  does; a `word-break` of the page's own still wins where it applies.

## Diagrams

Draw as the engineer who has to live with the decision. A diagram earns
its place when it shows a mechanism the reader would otherwise assemble
from prose: where data flows, which parts talk, what one option adds or
removes. If a sentence says it faster, write the sentence.

- Draw the mechanism, not its name: the path a request takes, the store it
  writes to, the arrow that disappears.
- Label every arrow with what it does ("writes", "retries after 30s").
- Draw as much as the decision turns on, no more.
- Hand-written inline SVG with native shapes and `<text>`, on a grid, with
  even gaps. Strokes and text in `currentColor` or the theme variables;
  one literal hue for the element the work is about.
- A library from the hosts `redpact guide` lists (Mermaid, Chart.js,
  Plotly) is allowed, pinned to an exact version, when it does real work;
  inline SVG renders offline and follows the theme, so prefer it.

## Light and dark

Redpact sets `data-theme="light"` or `"dark"` on `<html>` and changes it
when the reader switches, without reloading. The `--rp-*` variables hold
the app's own colours and fonts in the current theme: `--rp-bg` is the
surface the report sits on. Build on them by default, so the report reads
as part of the app rather than a panel inside it. Give the work's own hue
to what the report is about, and paint a background of your own only when
the subject calls for one. Define each colour once for both themes, and
give the body an explicit background:

```css
:root { color-scheme: light dark; --bg: var(--rp-bg); --ink: var(--rp-fg); --accent: light-dark(#0b6bcb, #5aa2f0); }
:root[data-theme="light"] { color-scheme: light; }
:root[data-theme="dark"] { color-scheme: dark; }
* { box-sizing: border-box; min-width: 0; }
body { margin: 0; background: var(--bg); color: var(--ink); font: 16px/1.55 var(--rp-sans); overflow-x: clip; }
.fig { position: relative; min-height: 320px; }
.fig > svg { position: absolute; inset: 0; width: 100%; height: 100%; }
pre, .scroll { overflow-x: auto; }
```

The dark theme is the same idea at night: design its colours, do not
invert the light ones. Never key a colour to `prefers-color-scheme`: the
app's theme is what counts.

## Fonts

The system stacks in `--rp-sans` and `--rp-mono` read well in every
language and work offline. A Google Font may load through `<link
rel="stylesheet" href="https://fonts.googleapis.com/css2?family=…&display=swap">`;
keep a system stack as the fallback so the page still reads offline.

Most Latin faces have no Hangul, so Korean then falls back to another face
beside them, in other proportions and weights. For a page in Korean, load
a face that has it as well: IBM Plex Sans KR beside IBM Plex Sans, Noto
Sans KR after a Latin face, and keep it next in every `font-family`.

## Leave out

These make a page look generated rather than made for its work:

- a hero banner, a slogan, gradient titles, purple-to-blue backgrounds,
  neon or glow, big soft shadows
- a small label in tracked capitals or monospace above the title, a line
  of facts joined by dots, one word of the title in another colour
- cream with a serif and a rust or forest accent; navy or black with amber
- emoji as icons or section markers; everything centred
- three equal cards in a row, cards with a coloured side bar, sections
  numbered 01, 02, 03 when their order means nothing
- a theme switch: the app has one
- filler: restated numbers, tips, small print, long paragraphs

## When the work has no look of its own

Back-end, infrastructure and tooling work brings no colours or lettering,
and left alone such pages all come out white with one timid accent. Pick
one of these and use its type, ground and colours as written, in the
spirit of its layout:

- **Signal box.** Type: IBM Plex Sans 700 + IBM Plex Sans (IBM Plex Sans KR
  for Korean). Colour: warm
  white `#fbfaf7` ground, ink `#14171a`, signal red `#d7261e`, track grey
  `#8a9199`; night `#14171a`. Layout: one wide route diagram across the
  first screen, the text beneath in two columns.
- **Field notebook.** Type: Source Sans 3 800 + Source Sans 3 (Noto Sans KR
  for Korean). Colour:
  graph-paper white `#f7f9fb`, ink `#1b2430`, blue pencil `#1f5fbf`, marker
  yellow `#ffd84d` behind what changed; night `#10161d`. Layout: the
  picture as a ruled plate with numbered notes beside it.

Anything with a world of its own, the person's own words on style, a
style file or a design system ignores these.

## A project's own style

Set `report.style` to a Markdown file in the repository, for example
`.redpact/report-style.md`, in `.redpact/settings.json` or in the machine's
`config.json`. Read that file before you plan the page. It may give colours
for light and dark, fonts, a section order, pictures to prefer and things
to avoid; whatever it does not cover, this guide decides.

## Start writing

Keep your thinking short: what the reader must understand, the idea, the
picture and where each thing sits in the pane and full screen. Then write
the page once, letting the script derive numbers from `window.redpact` and
positions from the measured width and height.
