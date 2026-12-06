import { describe, expect, it, vi } from "vitest";
import { type BridgeWindow, installBridge } from "./reportBridge";
import type { ReportData } from "./reportDocument";

const data: ReportData = {
  version: 1,
  state: "review",
  facts: null,
  changes: [
    {
      path: "src/refund.ts",
      status: "modified",
      additions: 1,
      deletions: 1,
      hunks: [
        {
          oldStart: 1,
          newStart: 1,
          lines: [
            { kind: "ctx", text: "export function refund() {", oldNo: 1, newNo: 1 },
            { kind: "del", text: "  return 0;", oldNo: 2 },
            { kind: "add", text: "  return total;", newNo: 2 },
          ],
        },
        { oldStart: 40, newStart: 40, lines: [{ kind: "add", text: "// later", newNo: 40 }] },
      ],
    },
  ],
};

// page builds a document and a window around it that records what the
// bridge posts to the app.
function page(body: string) {
  const doc = document.implementation.createHTMLDocument("");
  doc.body.innerHTML = body;
  const posted: unknown[] = [];
  const listeners: ((e: MessageEvent) => void)[] = [];
  const parent = { postMessage: vi.fn((m: unknown) => posted.push(m)) };
  const win = {
    document: doc,
    parent,
    addEventListener: (_: string, f: (e: MessageEvent) => void) => listeners.push(f),
  } as unknown as BridgeWindow;
  installBridge(win, data);
  const send = (msg: unknown, source: unknown = parent) => listeners.forEach((f) => f({ data: msg, source } as MessageEvent));
  return { doc, win, posted, send };
}

const click = (el: Element) => {
  const e = new MouseEvent("click", { bubbles: true, cancelable: true });
  el.dispatchEvent(e);
  return e;
};

describe("installBridge", () => {
  it("gives the page Redpact's data", () => {
    const { win } = page("");
    expect(win.redpact?.version).toBe(1);
    expect(win.redpact?.changes?.[0].path).toBe("src/refund.ts");
  });

  it("asks the app to open web links, and opens none itself", () => {
    const { doc, posted } = page("<a href='https://example.com/doc'>doc</a><a href='mailto:x@example.com'>mail</a>");
    const [web, mail] = doc.querySelectorAll("a");
    expect(click(web).defaultPrevented).toBe(true);
    expect(click(mail).defaultPrevented).toBe(true);
    expect(posted).toEqual([{ redpact: "open-link", url: "https://example.com/doc" }]);
  });

  it("leaves links within the page alone", () => {
    const { doc, posted } = page("<a href='#risks'>risks</a><h2 id='risks'>Risks</h2>");
    expect(click(doc.querySelector("a")!).defaultPrevented).toBe(false);
    expect(posted).toEqual([]);
  });

  it("opens a changed file in the Changes tab from a link or a call", () => {
    const { doc, win, posted } = page("<a data-file='src/refund.ts'>refund</a><a href='redpact:changes/src/b.ts'>b</a>");
    const [a, b] = doc.querySelectorAll("a");
    expect(click(a).defaultPrevented).toBe(true);
    click(b);
    win.redpact!.openFile("src/c.ts");
    expect(posted).toEqual([
      { redpact: "open-file", path: "src/refund.ts" },
      { redpact: "open-file", path: "src/b.ts" },
      { redpact: "open-file", path: "src/c.ts" },
    ]);
  });

  it("draws a changed file's hunks where the page puts rp-diff", () => {
    const { doc, posted } = page(
      "<rp-diff file='src/refund.ts'></rp-diff><rp-diff file='src/refund.ts' lines='30-50'></rp-diff><rp-diff file='nope'></rp-diff>",
    );
    const [all, some, missing] = doc.querySelectorAll("rp-diff");
    expect([...all.querySelectorAll(".rp-del .rp-code")].map((c) => c.textContent)).toEqual(["  return 0;"]);
    expect([...all.querySelectorAll(".rp-add .rp-code")].map((c) => c.textContent)).toEqual(["  return total;", "// later"]);
    // lines keeps the hunks that touch those new lines.
    expect([...some.querySelectorAll(".rp-code")].map((c) => c.textContent)).toEqual(["// later"]);
    expect(missing.textContent).toContain("nope");
    click(all.querySelector(".rp-diff-file")!);
    expect(posted).toEqual([{ redpact: "open-file", path: "src/refund.ts" }]);
  });

  it("follows the app's theme, and only the app's", () => {
    const { doc, send } = page("");
    send({ redpact: "theme", theme: "dark", expanded: true });
    expect(doc.documentElement.dataset.expanded).toBe("true");
    expect(doc.documentElement.dataset.theme).toBe("dark");
    send({ redpact: "theme", theme: "light" }, {});
    expect(doc.documentElement.dataset.theme).toBe("dark");
  });
});
