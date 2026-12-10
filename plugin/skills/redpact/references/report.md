# Work report

Contents: submitting (the steps below), Writing the report (formats and
what Redpact gives the page), Making the page (what it holds, the plan,
building it, light and dark, fonts, what to leave out, styles).


Every worktree has one work report. It joins your summary with what Redpact
knows (commits, changed files, the verdict), and a person reads it and
either merges the work or asks for changes. Merging is the person's
decision.

1. After `redpact test --full` passes, commit the tested changes as they
   are. A report covers committed work only: `redpact result` refuses a
   worktree with changes that are not committed (`uncommitted`).
   Committing the tested code as it is keeps the verdict, so no new run is
   needed.
2. Write the report to a file and run `redpact result --summary-file <file>`.
   `--summary "<text>"` passes short text inline.
3. In `review` the report waits for a person: stop and wait.
4. When a person asks for changes, `redpact status` and `redpact result`
   list them in `changeRequests`. Make the changes, run
   `redpact test --full`, commit, then submit a new summary, which answers
   the requests.

## Writing the report

A person reads the report to decide whether the work goes in, often without
reading the diff. Read this whole file before you make the page: Making the
page below says what the page holds and how to make it. A project may
describe its own style in a file that `report.style` names.

The `report` settings say in which language and format to write, and for
an HTML page which style file to follow, if any: `redpact context` prints
them as `report` (`language`, `format`, `style`), defaults filled in, from
`.redpact/settings.json` or the machine's `config.json`.
`redpact result` refuses a summary in another format with `invalid_request`.

- **html** (the default): one self-contained HTML page in a `.html` file,
  with its own `<style>` and `<script>`. It runs in a frame of its own and
  loads what a Claude artifact may: scripts from cdnjs.cloudflare.com,
  cdn.jsdelivr.net/npm/, unpkg.com, cdn.tailwindcss.com, code.jquery.com
  and cdn.plot.ly (pin an exact version), and fonts through a Google Fonts
  `<link rel="stylesheet">`. Nothing else loads: images and media only as
  `data:` or `blob:` URLs, and `fetch` reaches nowhere. Prefer inline SVG,
  HTML and CSS where they do, so the page still reads offline. Forms do not
  submit and windows do not open; use buttons and inputs with scripts
  instead.
- **markdown**: one Markdown file in a `.md` file, with headings, lists,
  tables and code blocks. It is shown as a quiet, readable page.
- **any**: either, as suits the report.

What Redpact gives the page:

- `window.redpact` holds the report's data when your scripts start:
  `version`, `state`, `facts` (the branch, commits, file counts and verdict
  as `redpact result` prints them) and `changes` (each changed file's
  `path`, `status`, `additions`, `deletions` and `hunks`; null when they
  could not be read). `redpact.openFile(path)` opens a changed file in the
  Diff tab.
- A link with `data-file="path"` or `href="redpact:changes/path"` opens a
  changed file in the Diff tab; an `https:` link opens in a new tab
  when the reader clicks it.
- CSS variables holding the app's own colours and fonts, in the theme the
  reader has chosen, which the page follows as they switch; `--rp-bg` is
  the app's surface, so a page on it reads as part of the app: `--rp-bg`, `--rp-fg`, `--rp-muted`, `--rp-line`,
  `--rp-soft`, `--rp-accent`, `--rp-add`, `--rp-add-bg`, `--rp-del`,
  `--rp-del-bg`, `--rp-warn`, `--rp-warn-bg`, `--rp-sans` and `--rp-mono`.
  The page starts with only a light reset: no body margin, fonts,
  colours. It fills the pane's width with no gutter; your styles decide
  the rest.

The format is told from the file's extension, or, for other names and for
`--summary`, from the text: text that starts with `<` is HTML.

What `redpact result` prints, and what each delivery means, is in
[commands.md](commands.md).

## Making the page

The sections above say how to submit a work report and what Redpact gives
the page. This one says how to make the page: decide what the reader
needs, plan the page in six lines, carry it with one picture, and build it
so it holds at every width. Follow it over any other design guide your
session has: only this one matches where the page runs.

### Who decides

1. What the person asked for in this conversation.
2. The style file that `report.style` names, if one is set. It wins over
   the rest of this section on every point it covers.
3. The repository's own design system (`DESIGN.md`, design tokens), when
   the work is about the repository's UI.
4. This section.

There is no house style. Each page takes the look its work calls for.

### What the page is for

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

Do not put code diffs in the page; the reader reads them in the Diff
tab. Link a file there with `data-file` when the text names it. Do not restate the verdict, the
commit list or the file list. Cut every sentence that does not help the
reader decide.

### The plan

Before writing, open the page's `<style>` with a six-line comment and
build to it:

```css
/* VOICE   work: dense, exact, calm
   IDEA    the real thing from this work's world the page behaves like
   PICTURE the one large custom graphic and what it shows
   COLOUR  two or three working colours on the app's ground and ink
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
- **COLOUR.** The page's ground and text are the app's (`--rp-bg`,
  `--rp-fg`, see Light and dark). If the work has colours of its own (the
  product's UI, a brand in the repository), they lead the rest. Otherwise
  commit: one dominant colour, one support, one sharp accent on what
  changed or must be read now.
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

### Substance

A striking page that says less than a plain one loses. Cover the work at
an expert's depth: the numbers that matter and what they mean, the case
that makes the mechanism click, the real terms of the field. Check every
claim against the code and the test results. Use the real names, values
and outputs from the work, never invented ones; when a figure is an
example, say so once in a small line. Everything the reader needs is
visible at load; only long reference material folds into `<details>`.
Tabs, switches and sliders are welcome when they let the reader see one
thing at a time, and every control drives what it sits beside.

### Build it not to break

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

### Diagrams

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
- A library from the hosts listed above (Mermaid, Chart.js,
  Plotly) is allowed, pinned to an exact version, when it does real work;
  inline SVG renders offline and follows the theme, so prefer it.

### Light and dark

Redpact sets `data-theme="light"` or `"dark"` on `<html>` and changes it
when the reader switches, without reloading. The `--rp-*` variables hold
the app's own colours and fonts in the current theme: `--rp-bg` is the
surface the report sits on. The page's ground is always `--rp-bg` and its
text `--rp-fg`, so the report reads as part of the app rather than a panel
inside it. Bands may tint that ground with `--rp-soft`, and a figure that
draws a real thing, such as a screen, may have the background that thing
has. Give the work's own hue to what the report is about. Define each
colour once for both themes, and give the body an explicit background:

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

### Fonts

The system stacks in `--rp-sans` and `--rp-mono` read well in every
language and work offline. A Google Font may load through `<link
rel="stylesheet" href="https://fonts.googleapis.com/css2?family=…&display=swap">`;
keep a system stack as the fallback so the page still reads offline.

Most Latin faces have no Hangul, so Korean then falls back to another face
beside them, in other proportions and weights. For a page in Korean, load
a face that has it as well: IBM Plex Sans KR beside IBM Plex Sans, Noto
Sans KR after a Latin face, and keep it next in every `font-family`.

### Leave out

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

### When the work has no look of its own

Back-end, infrastructure and tooling work brings no colours or lettering,
and left alone such pages all come out with one timid accent. Pick one of
these and use its type and working colours as written, on the app's ground
and ink, in the spirit of its layout:

- **Signal box.** Type: IBM Plex Sans 700 + IBM Plex Sans (IBM Plex Sans KR
  for Korean). Colour: signal red `#d7261e` on what changed, track grey
  `#8a9199` on what stays. Layout: one wide route diagram across the
  first screen, the text beneath in two columns.
- **Field notebook.** Type: Source Sans 3 800 + Source Sans 3 (Noto Sans KR
  for Korean). Colour: blue pencil `#1f5fbf`, marker yellow `#ffd84d`
  behind what changed. Layout: the picture as a ruled plate with numbered
  notes beside it.

Anything with a world of its own, the person's own words on style, a
style file or a design system ignores these.

### A project's own style

Set `report.style` to a Markdown file in the repository, for example
`.redpact/report-style.md`, in `.redpact/settings.json` or in the machine's
`config.json`. Read that file before you plan the page. It may give colours
for light and dark, fonts, a section order, pictures to prefer and things
to avoid; whatever it does not cover, this section decides.

### Start writing

Keep your thinking short: what the reader must understand, the idea, the
picture and where each thing sits in the pane and full screen. Then write
the page once, letting the script derive numbers from `window.redpact` and
positions from the measured width and height.
