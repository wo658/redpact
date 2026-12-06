import type { ReportData } from "./reportDocument";

// The bridge is the one script Redpact puts in a work report's page
// (decision 0026). The page runs in a frame with an origin of its own, so it
// reaches the app only through the messages sent here: open a
// changed file in the Changes tab, open a web link after a click. It also
// hands the page Redpact's data as window.redpact and draws <rp-diff>.
//
// installBridge is sent into the page as source text (installBridge.toString),
// so it must use nothing from outside its own body: no imports, no module
// constants, no helpers.

export interface BridgeApi extends ReportData {
  openFile: (path: string) => void;
  // Draws the <rp-diff> elements the page added after it loaded.
  drawDiffs: () => void;
}

export type BridgeWindow = Window & { redpact?: BridgeApi };

// Messages the bridge sends to the app, and the one it takes from it.
export type BridgeMessage = { redpact: "open-file"; path: string } | { redpact: "open-link"; url: string };
export type AppMessage = { redpact: "theme"; theme: string; expanded: boolean; data?: ReportData };

export function installBridge(win: BridgeWindow, data: ReportData): void {
  const doc = win.document;
  const post = (msg: BridgeMessage) => win.parent.postMessage(msg, "*");
  const openFile = (path: string) => post({ redpact: "open-file", path });
  const api: BridgeApi = { ...data, openFile, drawDiffs: () => {} };
  win.redpact = api;

  // The app tells the page when its theme changes; nobody else may.
  win.addEventListener("message", (e: MessageEvent) => {
    const msg = e.data as AppMessage | null;
    if (e.source === win.parent && msg && msg.redpact === "theme") {
      if (msg.data) {
        data = msg.data;
        Object.assign(api, data);
        api.drawDiffs();
      }
      doc.documentElement.dataset.expanded = String(msg.expanded === true);
      doc.documentElement.dataset.theme = msg.theme === "dark" ? "dark" : "light";
    }
  });

  // Every link goes through here: the frame opens nothing itself.
  doc.addEventListener("click", (e: MouseEvent) => {
    const target = e.target as Element | null;
    const link = target && target.closest ? target.closest("a, [data-file]") : null;
    if (!link) {
      return;
    }
    const file = link.getAttribute("data-file");
    const href = link.getAttribute("href") || "";
    if (file === null && (href === "" || href.charAt(0) === "#")) {
      return;
    }
    e.preventDefault();
    if (file !== null) {
      openFile(file);
    } else if (href.indexOf("redpact:changes/") === 0) {
      openFile(href.slice("redpact:changes/".length));
    } else if (/^https?:\/\//i.test(href)) {
      post({ redpact: "open-link", url: href });
    }
  });

  // <rp-diff file="path" lines="40-60"> draws that file's hunks, or those
  // that touch the new lines given.
  const drawDiff = (el: Element) => {
    const path = el.getAttribute("file") || "";
    const change = (data.changes || []).find((c) => c.path === path);
    el.textContent = "";
    el.classList.add("rp-diff");
    const head = doc.createElement("a");
    head.className = "rp-diff-file";
    head.setAttribute("data-file", path);
    head.textContent = path;
    el.appendChild(head);
    if (!change) {
      const none = doc.createElement("p");
      none.className = "rp-diff-none";
      none.textContent = data.changes ? "Not among the changed files: " + path : "The changes did not load.";
      el.appendChild(none);
      return;
    }
    const range = /^(\d+)-(\d+)$/.exec(el.getAttribute("lines") || "");
    const from = range ? Number(range[1]) : 0;
    const to = range ? Number(range[2]) : Infinity;
    const table = doc.createElement("table");
    for (const hunk of change.hunks) {
      const nums = hunk.lines.map((l) => ("newNo" in l ? l.newNo : 0)).filter((n) => n > 0);
      const last = nums.length ? Math.max(...nums) : hunk.newStart;
      if (last < from || hunk.newStart > to) {
        continue;
      }
      if (table.rows.length > 0) {
        const gap = table.insertRow();
        gap.className = "rp-gap";
        const cell = gap.insertCell();
        cell.colSpan = 3;
        cell.textContent = "⋯";
      }
      for (const line of hunk.lines) {
        const row = table.insertRow();
        row.className = "rp-" + line.kind;
        row.insertCell().textContent = "oldNo" in line ? String(line.oldNo) : "";
        row.insertCell().textContent = "newNo" in line ? String(line.newNo) : "";
        const code = row.insertCell();
        code.className = "rp-code";
        code.textContent = line.text;
      }
    }
    el.appendChild(table);
  };
  const drawAll = () => doc.querySelectorAll("rp-diff").forEach(drawDiff);
  api.drawDiffs = drawAll;
  if (doc.readyState === "loading") {
    doc.addEventListener("DOMContentLoaded", drawAll);
  } else {
    drawAll();
  }
}
