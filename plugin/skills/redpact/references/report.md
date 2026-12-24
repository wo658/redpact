# Work report

Every worktree has one work report. It joins your summary with what Redpact
knows (commits, changed files, the verdict), and a person reads it and
either merges the work or asks for changes. Merging is the person's
decision.

1. When the verdict of `redpact test --full` is `ready`, commit the tested changes as they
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
reading the diff. Read this file before writing. A project may
describe its own style in a file that `report.style` names.

The `report` settings say in which language and format to write, and for
an HTML page which style file to follow, if any: `redpact context` prints
them as `report` (`language`, `format`, `style`), defaults filled in, from
`.redpact/settings.json` or the machine's `config.json`. Without a `language`,
write in the one the user uses with you.
`redpact result` refuses a summary in another format with `invalid_request`.

- **html** (the default) is one self-contained HTML fragment in a `.html`
  file. Redpact displays it in the Description section of Overview in an
  isolated frame. Use inline HTML, SVG, CSS and JavaScript. Images can
  use data or blob URLs. Remote scripts, external fonts, requests, form
  submission and pop-ups are blocked.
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
  changed file in the Diff tab. External links are disabled.
- CSS variables holding the app's own colours and fonts, in the theme the
  reader has chosen, which the page follows as they switch; `--rp-bg` is
  the app's surface, so a page on it reads as part of the app: `--rp-bg`, `--rp-fg`, `--rp-muted`, `--rp-line`,
  `--rp-soft`, `--rp-accent`, `--rp-add`, `--rp-add-bg`, `--rp-del`,
  `--rp-del-bg`, `--rp-warn`, `--rp-warn-bg`, `--rp-sans` and `--rp-mono`.
  Redpact supplies the font, foreground and transparent background and
  fits the frame to the height of your content.

The format is told from the file's extension, or, for other names and for
`--summary`, from the text: text that starts with `<` is HTML.

What `redpact result` prints, and what each delivery means, is in
[commands.md](commands.md).

## Writing an inline description

### Who decides

1. What the person asked for in this conversation.
2. The style file in the repository that `report.style` names, if one is set.
   It covers only how the page looks and is laid out, and there it comes
   before the rest of this section.
3. The repository's own design system (`DESIGN.md`, design tokens), when
   the work is about the repository's UI.
4. This section.

### Show the change

Write for someone deciding whether to merge without reading the diff.
Open with the situation that prompted the work and what the reader can
now do. Pick one concrete case that makes the difference easy to see.
Carry that same case through the explanation, including the decision,
its cost and any remaining uncertainty.

Design the main visual around the part a reader would otherwise have to
reconstruct. Give it enough room near the opening to read at a glance.
Choose the form that best explains this particular change.

| Change | What to show |
| --- | --- |
| UI change | Recreate the affected part of the screen in HTML and CSS. Let the reader try the action and see the resulting state. |
| Bug fix | Replay the failing input before and after the fix. Mark the first point where the outcomes diverge. |
| Workflow or state transition | Trace one event through the system. Label what triggers each step and highlight the changed path. |
| API or CLI | Pair a realistic request or command with its output. Annotate the value that changes the caller's next decision. |
| Architecture | Draw the relevant dependencies at the same scale before and after. Show which component now owns the decision. |
| Measured result | Plot the baseline and result on a common scale. Include units, conditions and the practical effect of the difference. |

For example, show a retry fix on a shared timeline. Align both attempts
at the timeout, then mark where a second charge used to occur and where
the saved result now returns. Put the reason for reusing the result
beside that point. A simple wording change may need only the two lines
of copy in context.

### Visual hierarchy

- Lead with the finding. Give sections headings that state what happens,
  such as "A retry reuses the first payment". Place evidence and caveats
  beside the claim they qualify.
- Align comparable elements and keep unchanged parts quiet. Use spacing,
  type weight and contrast to guide the eye to the changed detail.
  Reserve accents for information that carries meaning. Check light and
  dark themes, including labels and controls inside the illustration.
- Make the initial view explain the result on its own. Add a switch,
  replay or input when trying another state teaches the reader something.
  Keep the surrounding layout stable as the example changes and make
  the starting state easy to recover.
- Keep the composition specific to the work. Skip decorative banners,
  repeated metric cards and controls that imitate unavailable actions.

### Layout

Overview supplies the title, author, branches, version, status, tests,
files and activity. Omit duplicate headers, navigation, outer frames
and code diffs. Write only the content inside the body. Set the language on the outer
element, for example `<section lang="ko">`. Inherit the app's typography,
use small section headings and use `--rp-mono` for code and paths.
Keep the outer edges flush with the surrounding text. Scope styles to
your content. Use `--rp-fg` for text, `--rp-muted` for labels and
`--rp-soft` for a figure background. Follow the current theme through
the supplied variables and `html[data-theme]`.

Keep content in normal flow. The reader can open the Agent panel or
expand the report to full screen. Stack columns as space narrows. Avoid
viewport heights, fixed positioning, vertical scroll areas and scripts
that set the frame height. Redpact measures the body as content changes.

### Substance

Check each claim against the code and available evidence. Use actual
values and outputs when available. Label illustrative data once near
the example. Distinguish a simulation from an observed result. Mention
what still needs a manual check and why it matters. Keep the conclusion
and important limitations visible, even if scripts fail. Reserve
`<details>` for longer supporting material.

### Responsive content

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
- One script error blanks every graphic: put your script after the content,
  wrap it in `{ }`, declare before use, and keep fixed text in the HTML,
  not in strings. Values from `window.redpact` are text: set them with
  `textContent`, or escape them before they join an HTML or SVG string.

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

### A project's own style

When people set `report.style`, it names a Markdown file in the repository,
for example `.redpact/report-style.md`. Read that file before you plan the
page, for its look only. It may give colours
for light and dark, fonts, a section order, pictures to prefer and things
to avoid; whatever it does not cover, this section decides.
