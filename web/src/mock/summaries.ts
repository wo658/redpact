// Work report pages the sample agents submitted, made as the entry skill's
// references/report.md asks: the finding as the title, one picture of the
// mechanism, what was decided against what, a list to tick and what is
// left. The demo is what people judge Redpact's reports by, so these follow
// the skill rather than show off every feature of the page.

interface Page {
  title: string;
  // The six-line plan the guide asks for, kept at the top of the style.
  plan: string;
  // The work's own hues: --accent, --warn, --warn-bg, --ok, --no and any
  // extra. The ground, ink and lines are always the app's (GROUND).
  colours: string;
  css: string;
  body: string;
  script?: string;
}

// The page sits on the app's own surface and follows its theme, as the
// guide's Light and dark asks: only the work's hues are the page's own.
// --soft is the surface figures and controls sit on, the same ground.
const GROUND = `
--bg: var(--rp-bg); --ink: var(--rp-fg); --muted: var(--rp-muted); --line: var(--rp-line); --soft: var(--rp-bg);`;

// Shared bones: the reset and type scale every page starts from, and the
// checklist counter. Each page brings its own colours and picture. The page
// uses a wide pane: content up to 1240px with a gutter of its own, and from
// 960px each section's heading takes a column beside its body, so no
// section is a narrow column beside empty space.
const BASE = `
:root { color-scheme: light dark; }
:root[data-theme="light"] { color-scheme: light; }
:root[data-theme="dark"] { color-scheme: dark; }
* { box-sizing: border-box; min-width: 0; }
body { margin: 0; background: var(--bg); color: var(--ink); font: 16px/1.55 var(--rp-sans); overflow-x: clip; }
main { max-width: 1240px; margin: 0 auto; padding: clamp(24px, 4vw, 48px) clamp(16px, 4vw, 48px); }
h1 { margin: 0 0 12px; font-size: clamp(28px, 4.2vw, 38px); line-height: 1.12; letter-spacing: -0.02em; text-wrap: balance; }
.lead { margin: 0 0 24px; max-width: 64ch; color: var(--muted); font-size: 17px; }
section { padding: 28px 0 4px; border-top: 1px solid var(--line); margin-top: 28px; }
h2 { margin: 0 0 12px; font-size: 20px; line-height: 1.25; text-wrap: balance; }
@media (min-width: 960px) {
  section { display: grid; grid-template-columns: minmax(0, 17rem) minmax(0, 1fr); column-gap: clamp(32px, 4vw, 64px); align-items: start; }
  section > h2 { grid-column: 1; grid-row: 1 / span 12; }
  section > :not(h2) { grid-column: 2; }
}
p { margin: 0 0 12px; max-width: 68ch; }
code, .mono { font-family: var(--rp-mono); font-size: 14px; }
a[data-file] { font-family: var(--rp-mono); font-size: 14px; color: var(--accent); }
small, .note { color: var(--muted); font-size: 13px; }
.scroll { overflow-x: auto; }
table.decided { width: 100%; border-collapse: collapse; font-size: 15px; }
.decided th, .decided td { padding: 10px 12px 10px 0; border-bottom: 1px solid var(--line); text-align: left; vertical-align: top; }
.decided th { color: var(--muted); font-weight: 500; font-size: 13px; }
.decided td:first-child { font-weight: 600; }
.checks { margin: 0; padding: 0; list-style: none; }
.checks label { display: flex; gap: 12px; align-items: flex-start; min-height: 44px; padding: 10px 0; cursor: pointer; }
.checks input { flex: none; width: 20px; height: 20px; margin: 2px 0 0; accent-color: var(--accent); }
.checks input:checked + span { color: var(--muted); text-decoration: line-through; }
.checks input:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
.count { color: var(--muted); font-size: 15px; font-weight: 400; }
.left { margin: 0; padding: 16px 18px; border: 1px solid var(--warn); border-radius: 10px; background: var(--warn-bg); }
.left li + li { margin-top: 8px; }
.left ul { margin: 0; padding-left: 20px; }
.left strong { color: var(--warn); }
button { min-height: 44px; }
button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
`;

const CHECKS = `
const boxes = document.querySelectorAll('.checks input');
const count = document.getElementById('count');
const tally = () => { let n = 0; boxes.forEach((b) => { if (b.checked) n++; }); if (count) count.textContent = n + ' of ' + boxes.length + ' done'; };
boxes.forEach((b) => b.addEventListener('change', tally));
tally();
`;

function page(p: Page): string {
  return [
    `<!doctype html><html lang="en"><head><title>${p.title}</title><style>`,
    `/* ${p.plan.trim()} */`,
    `:root { ${GROUND.trim()} ${p.colours.trim()} }`,
    BASE,
    p.css,
    "</style></head><body><main>",
    p.body,
    "</main>",
    `<script>{${CHECKS}${p.script ?? ""}}</script>`,
    "</body></html>",
  ].join("\n");
}

const checks = (items: string[]) =>
  `<ul class="checks">${items.map((i) => `<li><label><input type="checkbox"><span>${i}</span></label></li>`).join("")}</ul>`;

const decided = (rows: [string, string, string][]) =>
  `<div class="scroll"><table class="decided"><thead><tr><th>Chosen</th><th>Instead of</th><th>Why</th></tr></thead><tbody>${rows
    .map((r) => `<tr><td>${r[0]}</td><td>${r[1]}</td><td>${r[2]}</td></tr>`)
    .join("")}</tbody></table></div>`;

// Field notebook: blue pencil, marker yellow on what changed.
const NOTEBOOK = `
--accent: light-dark(#1f5fbf, #7aa8f0);
--mark: light-dark(#ffd84d, #8a7420); --warn: light-dark(#8a5a00, #f0c36a); --warn-bg: light-dark(#fff6d9, #2a2310);
--ok: light-dark(#1d7a46, #6fd39b); --no: light-dark(#b3261e, #ff8a80);`;

// Signal box: one signal red, track grey.
const SIGNAL = `
--accent: light-dark(#d7261e, #ff6b5f);
--track: light-dark(#8a9199, #6b737b); --warn: light-dark(#8a5a00, #f0c36a); --warn-bg: light-dark(#fbf1d9, #2a2412);
--ok: light-dark(#1d7a46, #6fd39b); --no: light-dark(#d7261e, #ff6b5f);`;

const orderRefund = page({
  title: "Partial refunds",
  plan: `VOICE   work: dense, exact, calm
   IDEA    the order's ledger: what was captured, what went back, what is left
   PICTURE one 30.00 capture as a strip; pick a refund and see the strip and the API answer change
   COLOUR  field notebook: the app's ground and ink, blue pencil, marker yellow on the refused part
   TYPE    system sans for text, mono for the request and response
   LAYOUT  title and lead over a full-width strip, the call under it; stacks below 600px`,
  colours: NOTEBOOK,
  css: `
.fig { padding: 20px; border: 1px solid var(--line); border-radius: 12px; background: var(--soft); }
.amounts { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; margin: 0 0 18px; }
.amounts span { margin-right: 4px; color: var(--muted); font-size: 15px; }
.amounts button { padding: 0 16px; border: 1px solid var(--line); border-radius: 999px; background: none; cursor: pointer; font-variant-numeric: tabular-nums; }
.amounts button[aria-pressed="true"] { border-color: var(--accent); background: var(--accent); color: var(--soft); }
.strip { position: relative; display: flex; height: 44px; border-radius: 8px; overflow: hidden; background: color-mix(in srgb, var(--ink) 6%, transparent); }
.strip div { display: flex; align-items: center; padding: 0 10px; white-space: nowrap; font-size: 13px; font-variant-numeric: tabular-nums; transition: width .3s ease; }
.strip div:empty { padding: 0; }
.done { background: color-mix(in srgb, var(--accent) 35%, transparent); }
.now { background: var(--accent); color: var(--soft); }
.over { background: repeating-linear-gradient(135deg, var(--mark) 0 6px, transparent 6px 12px); color: var(--ink); }
.scale { display: flex; justify-content: space-between; margin: 6px 0 18px; color: var(--muted); font-size: 13px; font-variant-numeric: tabular-nums; }
.call { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 12px; }
.call pre { margin: 0; padding: 12px 14px; border: 1px solid var(--line); border-radius: 8px; font: 14px/1.5 var(--rp-mono); white-space: pre-wrap; }
.status { font-weight: 700; }
.status.ok { color: var(--ok); } .status.no { color: var(--no); }
@media (max-width: 600px) { .call { grid-template-columns: minmax(0, 1fr); } }
@media (prefers-reduced-motion: reduce) { .strip div { transition: none; } }`,
  body: `
<h1>Support can refund part of an order, and never more than was captured</h1>
<p class="lead"><code>POST /orders/{id}/refunds</code> takes an amount. Each refund is a row of its own, checked against what is left of the capture before any money moves.</p>
<figure class="fig" style="margin:0">
  <div class="amounts" role="group" aria-label="Refund to try"><span>Order 481 already had 10.00 refunded. Refund now:</span>
    <button type="button" data-amount="5" aria-pressed="false">5.00</button>
    <button type="button" data-amount="20" aria-pressed="false">20.00</button>
    <button type="button" data-amount="25" aria-pressed="true">25.00</button>
  </div>
  <div class="strip" id="strip" aria-hidden="true"><div class="done" style="width:33.33%">10.00 refunded</div><div class="now" id="now"></div><div class="over" id="over"></div></div>
  <div class="scale" aria-hidden="true"><span>0</span><span>captured 30.00</span></div>
  <div class="call">
    <pre id="req"></pre>
    <pre id="res" aria-live="polite"></pre>
  </div>
  <figcaption class="note" style="margin-top:12px">The figures are the api test's order: 30.00 captured, one refund of 10.00 before.</figcaption>
</figure>
<section>
  <h2>The limit is enforced where the money moves, not in the controller</h2>
  <p><a data-file="src/orders/RefundService.kt">RefundService.kt</a> locks the order row, sums its refunds and refuses an amount above what is left. The scheduled jobs that refund cancelled orders call the same service, so they get the same rule.</p>
  <p>Only after the row is written does <a data-file="src/payments/PaymentClient.kt">PaymentClient.kt</a> ask the gateway for the refund. A gateway error rolls the row back, so a refund on record always went through.</p>
</section>
<section>
  <h2>What was decided</h2>
  ${decided([
    ["A refunds table (V14)", "Negative order lines", "Order totals and every report built on them stay as they are."],
    [
      "Lock the order row while checking",
      "An optimistic version column",
      "Two agents refunding at once is the case support hits; a lock makes the second wait, not fail.",
    ],
    [
      "422 with the amount left",
      "409 Conflict",
      "Nothing conflicts: the request asks for more than exists, and the body says how much does.",
    ],
  ])}
</section>
<section>
  <h2>Try it by hand <span class="count" id="count"></span></h2>
  ${checks([
    "Place an order of 30.00 and capture it.",
    "Refund 10.00: answered 201, the order shows 20.00 left.",
    "Refund 25.00: refused with 422 and nothing reaches the gateway.",
    "Send two refunds of 20.00 at once: one 201, one 422.",
  ])}
</section>
<section>
  <h2>What is left</h2>
  <div class="left"><ul>
    <li><strong>Not tested:</strong> a chargeback after a partial refund. The payment mock has no chargebacks, so what the ledger shows then is unknown.</li>
    <li>Refunds in a currency with no minor unit (JPY) round as the gateway does; no test covers it.</li>
  </ul></div>
</section>`,
  script: `
const left = 20;
const buttons = document.querySelectorAll('.amounts button');
const now = document.getElementById('now');
const over = document.getElementById('over');
const req = document.getElementById('req');
const res = document.getElementById('res');
const pct = (n) => (n / 30 * 100).toFixed(2) + '%';
const show = (amount) => {
  buttons.forEach((b) => b.setAttribute('aria-pressed', String(Number(b.dataset.amount) === amount)));
  const fits = amount <= left;
  now.style.width = pct(fits ? amount : 0);
  now.textContent = fits ? amount.toFixed(2) + ' now' : '';
  over.style.width = pct(fits ? 0 : left);
  over.textContent = fits ? '' : 'asks ' + amount.toFixed(2) + ', only ' + left.toFixed(2) + ' left';
  req.textContent = 'POST /orders/481/refunds\\n{ "amount": ' + amount.toFixed(2) + ' }';
  res.innerHTML = '';
  const status = document.createElement('span');
  status.className = 'status ' + (fits ? 'ok' : 'no');
  status.textContent = fits ? '201 Created' : '422 Unprocessable Content';
  res.append(status, document.createTextNode(fits
    ? '\\n{ "refunded": ' + amount.toFixed(2) + ', "left": ' + (left - amount).toFixed(2) + ' }'
    : '\\n{ "error": "only ' + left.toFixed(2) + ' is left to refund" }'));
};
buttons.forEach((b) => b.addEventListener('click', () => show(Number(b.dataset.amount))));
show(25);
`,
});

// Markdown, which this repository's settings also accept: the format is the
// demo of a report that is text first.
const paymentTimeout = [
  "## Payments survive a slow gateway, but a retry can still charge twice",
  "",
  "Raises the payment client timeout from 5 s to 10 s and retries a capture **once** when the gateway answers 504. Two api tests fail on purpose: they show the double charge below, which this work does not fix yet.",
  "",
  "### When the gateway answers after the retry",
  "",
  "You asked what happens then. The first capture is still running at the gateway when the client gives up and sends the second, and both go through:",
  "",
  "| Time | Payment client | Gateway |",
  "|---:|---|---|",
  "| 0 s | sends capture A | starts A |",
  "| 10 s | gives up on A, sends capture B | still working on A |",
  "| 12 s | | **charges A** |",
  "| 13 s | gets 200 for B | **charges B** |",
  "",
  "Without an idempotency key the gateway takes B for a new payment. `PaymentClientTest.capture_is_idempotent` sends the same order twice and expects one charge, so it fails. `OrderApiTest.checkout_with_slow_gateway` sees the second charge on the order.",
  "",
  "### What was decided",
  "",
  "| Chosen | Instead of | Why |",
  "|---|---|---|",
  "| 10 s timeout | 30 s | The gateway's p99 is 7.8 s; 30 s would hold a checkout thread for most of a minute. |",
  "| One retry, on 504 only | Retry every 5xx | A 500 may mean the charge happened; only 504 says the gateway did not answer. |",
  "",
  "### Check by hand",
  "",
  "- [ ] Point `PAYMENT_GATEWAY_URL` at the slow mock (`delay=12s`) and check out once.",
  "- [ ] The order shows **two** charges: this is the bug the failing tests catch.",
  "",
  "### Left",
  "",
  "- **Blocks the merge:** send an `Idempotency-Key` (the order id) with every capture, so the gateway answers B with A's result. Not started: it needs the gateway's sandbox key, which is not set in this worktree.",
].join("\n");

const searchIndex = page({
  title: "Fuzzy product search",
  plan: `VOICE   work: exact, a little playful in the examples
   IDEA    a search results page with the score each row earned
   PICTURE the results for a typed query as ranked rows, each with its similarity bar and the 0.3 cut-off line
   COLOUR  field notebook: blue pencil for scores, marker yellow on the cut-off
   TYPE    system sans, mono for queries
   LAYOUT  title over the query switch and the ranked rows at full width`,
  colours: NOTEBOOK,
  css: `
.fig { padding: 20px; border: 1px solid var(--line); border-radius: 12px; background: var(--soft); }
.queries { display: flex; flex-wrap: wrap; gap: 8px; margin: 0 0 16px; }
.queries button { padding: 0 14px; border: 1px solid var(--line); border-radius: 8px; background: none; cursor: pointer; font: 14px var(--rp-mono); }
.queries button[aria-pressed="true"] { border-color: var(--accent); color: var(--accent); box-shadow: inset 0 0 0 1px var(--accent); }
.rows { position: relative; display: grid; gap: 6px; margin: 0; padding: 0; list-style: none; }
.rows li { display: grid; grid-template-columns: minmax(0, 13em) minmax(0, 1fr) 3.5em; gap: 12px; align-items: center; min-height: 32px; font-size: 15px; }
.rows .bar { height: 10px; border-radius: 5px; background: color-mix(in srgb, var(--ink) 7%, transparent); position: relative; }
.rows .bar i { position: absolute; inset: 0 auto 0 0; border-radius: 5px; background: var(--accent); }
.rows .out { color: var(--muted); }
.rows .out .bar i { background: color-mix(in srgb, var(--ink) 25%, transparent); }
.rows .score { text-align: right; font-variant-numeric: tabular-nums; font-size: 13px; }
.cut { position: absolute; top: -6px; bottom: -6px; width: 2px; background: var(--mark); }
.cutlabel { margin: 10px 0 0; font-size: 13px; color: var(--muted); }
.empty { margin: 0; padding: 12px 0; color: var(--muted); }
@media (max-width: 600px) { .rows li { grid-template-columns: minmax(0, 1fr) 3.5em; } .rows .bar { grid-column: 1 / -1; grid-row: 2; } }`,
  body: `
<h1>Product search finds names even when they are misspelled</h1>
<p class="lead"><code>GET /search?q=</code> ranks products by how many three-letter pieces of the name they share with the query, so “wirless hedphones” still finds the headphones.</p>
<figure class="fig" style="margin:0">
  <div class="queries" role="group" aria-label="Query">
    <button type="button" data-q="0" aria-pressed="true">wirless hedphones</button>
    <button type="button" data-q="1" aria-pressed="false">usb c cabel</button>
    <button type="button" data-q="2" aria-pressed="false">tv</button>
  </div>
  <div id="results"></div>
  <p class="cutlabel">Rows right of the yellow line (similarity 0.3) are returned, best first; the rest are left out.</p>
  <figcaption class="note">Scores are pg_trgm's similarity on the api tests' catalog of 40 products.</figcaption>
</figure>
<section>
  <h2>A trigram index answers in under 3 ms on the test catalog</h2>
  <p><a data-file="db/migration/V15__product_trigram.sql">V15__product_trigram.sql</a> adds a GIN index on <code>lower(name)</code> with <code>gin_trgm_ops</code>. <a data-file="src/search/SearchController.kt">SearchController.kt</a> filters with the <code>%</code> operator and orders by similarity, then by id, so the order is stable across pages.</p>
  <p>Pages use a keyset (the last score and id) rather than an offset, so page 5 costs what page 1 costs.</p>
</section>
<section>
  <h2>What was decided</h2>
  ${decided([
    ["pg_trgm in the existing Postgres", "Elasticsearch", "No new service to run and keep in sync; 40k products fit an index easily."],
    [
      "Similarity 0.3 as the cut-off",
      "Return everything ranked",
      "Below 0.3 the matches are noise: “tv” would list every product with “t” and “v”.",
    ],
    ["Keyset pages", "OFFSET and LIMIT", "Offsets rescan every skipped row and shift when products are added."],
  ])}
</section>
<section>
  <h2>Try it by hand <span class="count" id="count"></span></h2>
  ${checks([
    "Search “wirless hedphones”: Wireless Headphones comes first.",
    "Follow the next-page link twice: no product shows on two pages.",
    "Search “tv”: see the gap described below.",
  ])}
</section>
<section>
  <h2>What is left</h2>
  <div class="left"><ul>
    <li><strong>Short queries find almost nothing:</strong> one or two letters make too few trigrams to reach 0.3, so “tv” returns no rows. A prefix search for short queries would fix it.</li>
    <li>Not measured on a catalog of production size; the 3 ms is for 40 products.</li>
  </ul></div>
</section>`,
  script: `
const data = [
  [['Wireless Headphones', 0.62], ['Wireless Earbuds', 0.41], ['Headphone Stand', 0.33], ['Wired Headset', 0.24], ['Wireless Mouse', 0.21]],
  [['USB-C Cable 2 m', 0.55], ['USB-C Charger', 0.36], ['Cable Organizer', 0.31], ['HDMI Cable', 0.26], ['USB Hub', 0.22]],
  [['TV Wall Mount', 0.18], ['Smart TV 55"', 0.15], ['TV Remote', 0.14]],
];
const cut = 0.3;
const results = document.getElementById('results');
const buttons = document.querySelectorAll('.queries button');
const show = (i) => {
  buttons.forEach((b) => b.setAttribute('aria-pressed', String(Number(b.dataset.q) === i)));
  const list = document.createElement('ul');
  list.className = 'rows';
  data[i].forEach(([name, score]) => {
    const li = document.createElement('li');
    if (score < cut) li.className = 'out';
    const label = document.createElement('span');
    label.textContent = (score < cut ? '✕ ' : '✓ ') + name;
    const bar = document.createElement('span');
    bar.className = 'bar';
    const fill = document.createElement('i');
    fill.style.width = (score * 100) + '%';
    const line = document.createElement('span');
    line.className = 'cut';
    line.style.left = (cut * 100) + '%';
    bar.append(fill, line);
    const s = document.createElement('span');
    s.className = 'score';
    s.textContent = score.toFixed(2);
    li.append(label, bar, s);
    list.append(li);
  });
  results.replaceChildren(list);
  if (data[i].every(([, score]) => score < cut)) {
    const p = document.createElement('p');
    p.className = 'empty';
    p.textContent = 'Nothing passes the cut-off: the API answers an empty page.';
    results.append(p);
  }
};
buttons.forEach((b) => b.addEventListener('click', () => show(Number(b.dataset.q))));
show(0);
`,
});

const upgradeSpring = page({
  title: "Spring Boot 4.0",
  plan: `VOICE   work: plain, reassuring where it is the same, sharp where it is not
   IDEA    the access table a security review signs off: every route, who may call it, before and after
   PICTURE a route-by-role table, one row changed and marked in red
   COLOUR  signal box: the app's ground and ink, signal red on the one change, track grey elsewhere
   TYPE    system sans, mono for routes
   LAYOUT  title over the full-width table; the table scrolls inside its own box when narrow`,
  colours: SIGNAL,
  css: `
.access { width: 100%; border-collapse: collapse; font-size: 15px; }
.access th, .access td { padding: 11px 12px; border-bottom: 1px solid var(--line); text-align: left; white-space: nowrap; }
.access thead th { color: var(--muted); font-weight: 500; font-size: 13px; }
.access td:first-child { font-family: var(--rp-mono); font-size: 14px; }
.access .same { color: var(--track); }
.access tr.changed td { background: color-mix(in srgb, var(--accent) 8%, transparent); }
.access tr.changed td:first-child { box-shadow: inset 3px 0 0 var(--accent); }
.access .was { text-decoration: line-through; color: var(--muted); }
.access .is { color: var(--accent); font-weight: 700; }
.box { border: 1px solid var(--line); border-radius: 12px; background: var(--soft); overflow-x: auto; }
.moves { display: grid; grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); gap: 8px 14px; align-items: center; font-size: 15px; }
.moves .arrow { color: var(--track); }
.moves code { overflow-wrap: anywhere; }
@media (max-width: 600px) { .moves { grid-template-columns: minmax(0, 1fr); } .moves .arrow { display: none; } .moves span:nth-child(3n+1) { margin-top: 10px; color: var(--muted); } }`,
  body: `
<h1>Spring Boot 4.0, and every route answers the same callers as before but one</h1>
<p class="lead">Spring Boot goes from 2.7 to 4.0 in one step. Security moves from the removed <code>WebSecurityConfigurerAdapter</code> to a <code>SecurityFilterChain</code> bean, rule for rule, except that Actuator stops being public.</p>
<div class="box"><table class="access">
  <thead><tr><th>Route</th><th>Anonymous</th><th>Customer</th><th>Admin</th><th></th></tr></thead>
  <tbody>
    <tr><td>/auth/**</td><td>✓ allowed</td><td>✓ allowed</td><td>✓ allowed</td><td class="same">same</td></tr>
    <tr><td>/products/**</td><td>✓ allowed</td><td>✓ allowed</td><td>✓ allowed</td><td class="same">same</td></tr>
    <tr><td>/orders/**</td><td>✕ 401</td><td>✓ own orders</td><td>✓ all</td><td class="same">same</td></tr>
    <tr><td>/admin/**</td><td>✕ 401</td><td>✕ 403</td><td>✓ allowed</td><td class="same">same</td></tr>
    <tr><td>/actuator/health</td><td>✓ allowed</td><td>✓ allowed</td><td>✓ allowed</td><td class="same">same</td></tr>
    <tr class="changed"><td>/actuator/**</td><td><span class="was">✓ allowed</span> <span class="is">✕ 401</span></td><td><span class="was">✓ allowed</span> <span class="is">✕ 403</span></td><td>✓ allowed</td><td class="is">changed</td></tr>
  </tbody>
</table></div>
<p class="note" style="margin-top:10px">Each row is a case in the api tests, which call every route as all three callers.</p>
<section>
  <h2>What moved, and where</h2>
  <div class="moves">
    <span><code>configure(HttpSecurity)</code> override</span><span class="arrow">→</span><span>a <code>SecurityFilterChain</code> bean in <a data-file="src/config/SecurityConfig.kt">SecurityConfig.kt</a></span>
    <span><code>antMatchers</code></span><span class="arrow">→</span><span><code>requestMatchers</code>, in the same order</span>
    <span>Security picked up by <code>@WebMvcTest</code> on its own</span><span class="arrow">→</span><span>imported in <a data-file="src/test/support/TestSlices.kt">TestSlices.kt</a></span>
  </div>
</section>
<section>
  <h2>What was decided</h2>
  ${decided([
    ["2.7 to 4.0 in one branch", "Stop at 3.x first", "3.x would have been a second rewrite of the same config a month later."],
    [
      "Close /actuator/** except health",
      "Keep it public",
      "/actuator/env printed the database URL to anyone; nothing outside the cluster reads it.",
    ],
  ])}
</section>
<section>
  <h2>Try it by hand <span class="count" id="count"></span></h2>
  ${checks([
    "Log in as a customer and open your orders.",
    "Open /admin as that customer: 403.",
    "Open /actuator/env without logging in: 401. /actuator/health still answers.",
  ])}
</section>
<section>
  <h2>What is left</h2>
  <div class="left"><ul>
    <li><strong>Check the dashboards:</strong> if a monitor scrapes <code>/actuator/prometheus</code> without credentials, it now gets 401.</li>
    <li>Jackson 3 writes dates the same way in every api test, but the mobile app's own parsing was not checked.</li>
  </ul></div>
</section>`,
});

const couponApi = page({
  title: "Coupons at checkout",
  plan: `VOICE   work: exact about money, short
   IDEA    the receipt the customer gets, with coupons ticked on and off
   PICTURE a live receipt for an 80.00 basket; ticking coupons applies the stacking rule or shows the refusal
   COLOUR  the app's ground and ink, green for money taken off, red for a refusal
   TYPE    system sans, tabular figures
   LAYOUT  the coupon switches beside the receipt on wide panes, above it when narrow`,
  colours: `
--accent: light-dark(#1f7a4a, #6fd39b);
--warn: light-dark(#8a5a00, #f0c36a); --warn-bg: light-dark(#fbf1d9, #2a2412); --ok: light-dark(#1f7a4a, #6fd39b); --no: light-dark(#b3261e, #ff8a80);`,
  css: `
.fig { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr); gap: 20px; align-items: start; }
.coupons { display: grid; gap: 8px; }
.coupons label { display: flex; gap: 12px; align-items: flex-start; min-height: 44px; padding: 12px 14px; border: 1px solid var(--line); border-radius: 10px; background: var(--soft); cursor: pointer; }
.coupons input { width: 20px; height: 20px; margin: 2px 0 0; accent-color: var(--accent); }
.coupons b { display: block; font-family: var(--rp-mono); font-size: 14px; }
.coupons small { display: block; }
.receipt { padding: 20px 22px; border: 1px solid var(--line); border-radius: 4px; background: var(--soft); font-variant-numeric: tabular-nums; }
.receipt .row { display: flex; justify-content: space-between; gap: 12px; padding: 4px 0; }
.receipt .off { color: var(--ok); }
.receipt .total { margin-top: 8px; padding-top: 10px; border-top: 1px dashed var(--line); font-size: 20px; font-weight: 700; }
.receipt .refused { margin-top: 12px; padding: 10px 12px; border-radius: 8px; color: var(--no); background: color-mix(in srgb, var(--no) 10%, transparent); font-size: 15px; }
@media (max-width: 600px) { .fig { grid-template-columns: minmax(0, 1fr); } }`,
  body: `
<h1>Coupons apply at checkout, and stack only when each one says it may</h1>
<p class="lead">A checkout takes any number of codes. Percentages come off first, then fixed amounts; at most one coupon may be non-stackable, and two are refused rather than one picked silently.</p>
<figure class="fig" style="margin:0">
  <div class="coupons" role="group" aria-label="Coupons on this checkout">
    <label><input type="checkbox" data-code="WELCOME10" checked><span><b>WELCOME10</b><small>10% off, not stackable</small></span></label>
    <label><input type="checkbox" data-code="SHIP5" checked><span><b>SHIP5</b><small>5.00 off, stackable</small></span></label>
    <label><input type="checkbox" data-code="BULK15"><span><b>BULK15</b><small>15% off over 60.00, not stackable</small></span></label>
  </div>
  <div class="receipt" id="receipt" aria-live="polite"></div>
</figure>
<p class="note" style="margin-top:12px">The basket and codes are the api tests' fixtures.</p>
<section>
  <h2>The rule lives in one place, the checkout</h2>
  <p><a data-file="src/orders/CheckoutService.kt">CheckoutService.kt</a> asks <a data-file="src/coupons/CouponService.kt">CouponService.kt</a> for the codes' terms, applies them in a fixed order and stores what each one took off, so a refund later knows what the customer paid. A total never goes below zero.</p>
</section>
<section>
  <h2>What was decided</h2>
  ${decided([
    [
      "Refuse two non-stackable coupons (422)",
      "Apply the better one",
      "The customer sees why; picking for them hides that the other code did nothing.",
    ],
    ["Percentages before fixed amounts", "The order the codes were typed", "The same codes always give the same total."],
  ])}
</section>
<section>
  <h2>Try it by hand <span class="count" id="count"></span></h2>
  ${checks([
    "Check out 80.00 with WELCOME10 and SHIP5: 67.00.",
    "Add BULK15 as well: refused, and the basket keeps its codes.",
    "Use a coupon past its end date: refused with the date in the message.",
  ])}
</section>
<section>
  <h2>What is left</h2>
  <div class="left"><ul>
    <li><strong>Usage limits can be overrun:</strong> a coupon's remaining uses are counted without a lock, so two checkouts at the same moment can both take the last use.</li>
  </ul></div>
</section>`,
  script: `
const terms = { WELCOME10: { pct: 10, stack: false }, SHIP5: { amount: 5, stack: true }, BULK15: { pct: 15, stack: false, over: 60 } };
const basket = 80;
const receipt = document.getElementById('receipt');
const boxes2 = document.querySelectorAll('.coupons input');
const money = (n) => n.toFixed(2);
const line = (label, value, cls) => {
  const row = document.createElement('div');
  row.className = 'row' + (cls ? ' ' + cls : '');
  const a = document.createElement('span'); a.textContent = label;
  const b = document.createElement('span'); b.textContent = value;
  row.append(a, b);
  return row;
};
const draw = () => {
  const codes = [];
  boxes2.forEach((b) => { if (b.checked) codes.push(b.dataset.code); });
  receipt.replaceChildren(line('Basket', money(basket)));
  const lone = codes.filter((c) => !terms[c].stack);
  if (lone.length > 1) {
    const r = document.createElement('div');
    r.className = 'refused';
    r.textContent = '✕ 422: ' + lone.join(' and ') + ' cannot be used together.';
    receipt.append(r);
    return;
  }
  let total = basket;
  codes.filter((c) => terms[c].pct).forEach((c) => {
    if (terms[c].over && basket <= terms[c].over) return;
    const off = total * terms[c].pct / 100;
    total -= off;
    receipt.append(line(c, '−' + money(off), 'off'));
  });
  codes.filter((c) => terms[c].amount).forEach((c) => {
    const off = Math.min(terms[c].amount, total);
    total -= off;
    receipt.append(line(c, '−' + money(off), 'off'));
  });
  receipt.append(line('Total', money(total), 'total'));
};
boxes2.forEach((b) => b.addEventListener('change', draw));
draw();
`,
});

const userRepository = page({
  title: "Split user repository",
  plan: `VOICE   work: structural, calm
   IDEA    a wiring plan: which caller is wired to which repository
   PICTURE callers on the left, repositories on the right, one row per caller, before and after behind a switch
   COLOUR  field notebook: blue pencil for reads, ink for writes, marker yellow on the facade
   TYPE    system sans, mono for class names
   LAYOUT  switch over a full-width wiring table; rows stack when narrow`,
  colours: NOTEBOOK,
  css: `
.switch { display: inline-flex; gap: 4px; padding: 4px; margin: 0 0 16px; border: 1px solid var(--line); border-radius: 10px; background: var(--soft); }
.switch button { padding: 0 18px; border: 0; border-radius: 7px; background: none; cursor: pointer; }
.switch button[aria-pressed="true"] { background: var(--accent); color: var(--soft); }
.wires { display: grid; gap: 8px; }
.wire { display: grid; grid-template-columns: minmax(0, 12em) minmax(0, 1fr); gap: 16px; align-items: center; padding: 12px 14px; border: 1px solid var(--line); border-radius: 10px; background: var(--soft); }
.wire > code { font-weight: 600; }
.to { display: flex; flex-wrap: wrap; gap: 8px; }
.to span { display: inline-flex; gap: 6px; align-items: center; padding: 4px 10px; border-radius: 6px; border: 1px solid var(--line); font-size: 14px; }
.to span::before { content: attr(data-how); color: var(--muted); font-size: 13px; }
.to .read { border-color: var(--accent); }
.to .facade { background: color-mix(in srgb, var(--mark) 45%, transparent); }
@media (max-width: 600px) { .wire { grid-template-columns: minmax(0, 1fr); gap: 8px; } }`,
  body: `
<h1>Reads and writes of users go through separate repositories</h1>
<p class="lead"><code>UserRepository</code> held 23 methods, reads and writes mixed. Reads now go to <code>UserReadRepository</code>, which runs in read-only transactions and can later point at a replica; writes go to <code>UserWriteRepository</code>.</p>
<div class="switch" role="group" aria-label="Show wiring"><button type="button" data-v="before" aria-pressed="false">Before</button><button type="button" data-v="after" aria-pressed="true">After</button></div>
<div class="wires" id="wires"></div>
<section>
  <h2>Only the login path moved; the rest go through a facade</h2>
  <p><a data-file="src/auth/LoginService.kt">LoginService.kt</a> calls the two new repositories directly. The other three callers still call <a data-file="src/users/UserRepository.kt">UserRepository.kt</a>, which is now a thin facade that hands each call to the right side, so they did not change.</p>
</section>
<section>
  <h2>What was decided</h2>
  ${decided([
    [
      "Keep UserRepository as a facade",
      "Move every caller now",
      "Moving three more services would triple the diff for no change in behaviour.",
    ],
    ["Read-only transactions on reads", "One transaction type", "Postgres skips write bookkeeping, and a replica can take them later."],
  ])}
</section>
<section>
  <h2>Try it by hand <span class="count" id="count"></span></h2>
  ${checks(["Log in: the last-login time updates.", "Open the admin user list: it loads as before."])}
</section>
<section>
  <h2>What is left</h2>
  <div class="left"><ul>
    <li><strong>Your call:</strong> keep the facade, or ask for the other three callers to move and delete it. The agent is waiting for that answer.</li>
  </ul></div>
</section>`,
  script: `
const plans = {
  before: [['LoginService', [['reads, writes', 'UserRepository', '']]], ['SignupService', [['writes', 'UserRepository', '']]], ['AdminUserController', [['reads', 'UserRepository', '']]], ['ProfileController', [['reads, writes', 'UserRepository', '']]]],
  after: [['LoginService', [['reads', 'UserReadRepository', 'read'], ['writes', 'UserWriteRepository', '']]], ['SignupService', [['writes', 'UserRepository (facade)', 'facade']]], ['AdminUserController', [['reads', 'UserRepository (facade)', 'facade']]], ['ProfileController', [['reads, writes', 'UserRepository (facade)', 'facade']]]],
};
const wires = document.getElementById('wires');
const buttons = document.querySelectorAll('.switch button');
const show = (v) => {
  buttons.forEach((b) => b.setAttribute('aria-pressed', String(b.dataset.v === v)));
  wires.replaceChildren(...plans[v].map(([caller, targets]) => {
    const row = document.createElement('div');
    row.className = 'wire';
    const c = document.createElement('code');
    c.textContent = caller;
    const to = document.createElement('div');
    to.className = 'to';
    targets.forEach(([how, name, cls]) => {
      const t = document.createElement('span');
      t.dataset.how = how + ' →';
      if (cls) t.className = cls;
      t.append(document.createTextNode(name));
      to.append(t);
    });
    row.append(c, to);
    return row;
  }));
};
buttons.forEach((b) => b.addEventListener('click', () => show(b.dataset.v)));
show('after');
`,
});

const stockAlerts = page({
  title: "Back-in-stock emails",
  plan: `VOICE   work: plain, honest about what was not verified
   IDEA    a route through the system, the way a signal box shows a line
   PICTURE the restock route as a row of stations with labelled arrows, the new steps marked red
   COLOUR  signal box: the app's ground and ink, signal red for the new steps, track grey for what existed
   TYPE    system sans, mono for classes
   LAYOUT  title and the warning first, the route full width under it, vertical below 600px`,
  colours: SIGNAL,
  css: `
.route { display: flex; align-items: stretch; gap: 0; margin: 8px 0 0; padding: 0; list-style: none; }
.route li { flex: 1 1 0; display: flex; flex-direction: column; gap: 6px; padding: 14px; border: 2px solid var(--track); border-radius: 10px; background: var(--soft); }
.route li.new { border-color: var(--accent); }
.route li b { font-size: 15px; }
.route li small { color: var(--muted); }
.route .arrow { flex: 0 0 76px; display: flex; flex-direction: column; justify-content: center; align-items: center; gap: 2px; padding: 0 6px; border: 0; background: none; color: var(--muted); font-size: 13px; text-align: center; }
.route .arrow::after { content: "→"; color: var(--track); font-size: 20px; line-height: 1; }
.tag { align-self: flex-start; padding: 2px 8px; border-radius: 999px; font-size: 13px; background: color-mix(in srgb, var(--accent) 12%, transparent); color: var(--accent); }
.unverified { margin: 0 0 24px; }
@media (max-width: 600px) { .route { flex-direction: column; } .route .arrow { flex-basis: auto; padding: 8px 0; } .route .arrow::after { content: "↓"; } }`,
  body: `
<h1>Customers who watch a product get one email when it is back in stock</h1>
<p class="lead">A customer can watch a sold-out product. When its stock goes from zero to more than zero, every watcher gets one email, and is not emailed again until they watch it anew.</p>
<div class="left unverified"><strong>Not verified end to end.</strong> The api tests did not run: <code>infra/mock-gateway/start.sh</code>, which starts the payment mock, is not executable in this worktree (exit 126). The unit tests pass, but nothing has sent a real email through the app yet.</div>
<ol class="route" aria-label="Restock route">
  <li><b>Stock update</b><small>ProductRepository</small></li>
  <li class="arrow" aria-hidden="true">0 → more</li>
  <li class="new"><span class="tag">new</span><b>Find watchers</b><small>StockAlertService</small></li>
  <li class="arrow" aria-hidden="true">one each</li>
  <li class="new"><span class="tag">new</span><b>Send email</b><small>mail outbox</small></li>
  <li class="arrow" aria-hidden="true">after sending</li>
  <li class="new"><span class="tag">new</span><b>Mark notified</b><small>stock_alert.notified_at</small></li>
</ol>
<section>
  <h2>The email goes out after the stock change commits</h2>
  <p><a data-file="src/catalog/ProductRepository.kt">ProductRepository.kt</a> publishes the change once its transaction commits; <a data-file="src/alerts/StockAlertService.kt">StockAlertService.kt</a> then queues one email per watcher in the outbox and sets <code>notified_at</code>, so a second restock the same day sends nothing.</p>
</section>
<section>
  <h2>What was decided</h2>
  ${decided([
    ["Send after commit", "Send inside the stock transaction", "A rolled-back restock must not email anyone."],
    ["One email per watch", "One per restock", "A product that flickers between 0 and 1 would spam its watchers."],
  ])}
</section>
<section>
  <h2>Try it by hand <span class="count" id="count"></span></h2>
  ${checks([
    "Run redpact doctor and make ./gradlew executable, then run the tests again.",
    "Watch a sold-out product, restock it: one email arrives.",
    "Restock it again: no second email.",
  ])}
</section>
<section>
  <h2>What is left</h2>
  <div class="left"><ul>
    <li><strong>No api test ran</strong>, so the email path is untested in the running app.</li>
    <li>No unsubscribe link yet; the email says how to stop watching in the account page.</li>
  </ul></div>
</section>`,
});

// The summary each sample branch submitted, by branch.
export const mockSummaries: Record<string, string> = {
  "feat/order-refund": orderRefund,
  "fix/payment-timeout": paymentTimeout,
  "feat/search-index": searchIndex,
  "chore/upgrade-spring": upgradeSpring,
  "feat/coupon-api": couponApi,
  "refactor/user-repository": userRepository,
  "feat/stock-alerts": stockAlerts,
};
