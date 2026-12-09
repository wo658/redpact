import { describe, expect, it } from "vitest";
import { REPORT_CSP, type ReportData, type ReportPalette, reportDocument } from "./reportDocument";

const parse = (html: string) => new DOMParser().parseFromString(html, "text/html");

const data: ReportData = {
  version: 2,
  state: "review",
  facts: null,
  changes: [{ path: "a.ts", status: "modified", additions: 1, deletions: 0, hunks: [] }],
};

describe("reportDocument", () => {
  it.each(["html", "markdown"] as const)("softens scrollbars inside %s reports", (format) => {
    const doc = parse(reportDocument("Scrollable content", format, "dark", data));
    expect(doc.head.querySelector("style[data-redpact]")?.textContent).toContain("::-webkit-scrollbar-thumb:hover");
  });

  it("hands the page the app's own colours and fonts for both themes, so --rp-bg is the app's surface", () => {
    const tone = (n: number) => `rgb(${n}, ${n}, ${n})`;
    const theme = (n: number) => ({
      bg: tone(n),
      fg: tone(n + 1),
      muted: tone(n + 2),
      line: tone(n + 3),
      soft: tone(n + 4),
      accent: tone(n + 5),
      add: tone(n + 6),
      addBg: tone(n + 7),
      del: tone(n + 8),
      delBg: tone(n + 9),
      warn: tone(n + 10),
      warnBg: tone(n + 11),
    });
    const palette: ReportPalette = { light: theme(200), dark: theme(20), sans: "Inter, sans-serif", mono: "JetBrains Mono, monospace" };
    const css =
      parse(reportDocument("<p>x</p>", "html", "dark", data, palette)).head.querySelector("style[data-redpact]")?.textContent ?? "";
    expect(css).toMatch(/:root \{ color-scheme: light; --rp-bg: rgb\(200, 200, 200\); --rp-fg: rgb\(201, 201, 201\);/);
    expect(css).toMatch(/:root\[data-theme="dark"\] \{ color-scheme: dark; --rp-bg: rgb\(20, 20, 20\);/);
    expect(css).toContain("--rp-sans: Inter, sans-serif;");
    expect(css).toContain("--rp-mono: JetBrains Mono, monospace;");
    expect(css).not.toContain("#0d1117");
  });

  it("keeps its own colours when the app's could not be read", () => {
    const css = parse(reportDocument("<p>x</p>", "html", "light", data)).head.querySelector("style[data-redpact]")?.textContent ?? "";
    expect(css).toContain("--rp-bg: #ffffff");
  });

  it("keeps an HTML report's content, styles and scripts", () => {
    const doc = parse(
      reportDocument("<style>h1{color:red}</style><h1 onclick='go()'>Refunds</h1><script>window.x=1</script>", "html", "light", data),
    );
    expect(doc.querySelector("h1")?.textContent).toBe("Refunds");
    expect(doc.querySelector("h1")?.getAttribute("onclick")).toBe("go()");
    expect([...doc.querySelectorAll("style")].some((s) => s.textContent?.includes("h1{color:red}"))).toBe(true);
    expect([...doc.body.querySelectorAll("script")].map((s) => s.textContent)).toEqual(["window.x=1"]);
  });

  it("turns Markdown into HTML and gives it a readable page", () => {
    const doc = parse(reportDocument("## Why\n\n- **fast**\n\n| a | b |\n|---|---|\n| 1 | 2 |\n", "markdown", "light", data));
    expect(doc.querySelector("h2")?.textContent).toBe("Why");
    expect(doc.querySelector("li strong")?.textContent).toBe("fast");
    expect(doc.querySelector("table td")?.textContent).toBe("1");
    expect(doc.body.classList.contains("rp-prose")).toBe(true);
  });

  it("keeps prose at a reading width and lets tables and code use the frame's width", () => {
    const doc = parse(reportDocument("# T\n\nText\n\n- item\n\n| a |\n|---|\n| 1 |\n\n```\ncode\n```\n", "markdown", "light", data));
    // The frame's page is rendered here so its own styles apply.
    document.head.innerHTML = doc.head.innerHTML;
    document.body.innerHTML = doc.body.innerHTML;
    document.body.className = doc.body.className;
    const width = (sel: string) => getComputedStyle(document.querySelector(sel)!).maxWidth;
    // jsdom turns ch into pixels, so this checks capped or not.
    for (const sel of ["h1", "p", "ul"]) {
      expect(width(sel)).toMatch(/px$/);
    }
    expect(width("table")).toBe("100%");
    expect(width("pre")).toBe("none");
    document.head.innerHTML = "";
    document.body.innerHTML = "";
    document.body.className = "";
  });

  // Korean breaks between any two syllables unless told otherwise, which
  // splits words across lines: "세 / 번". The page keeps its language and a
  // Korean page breaks between words.
  it("keeps the page's language and breaks Korean between words", () => {
    const render = (html: string, format: "html" | "markdown") => {
      const doc = parse(reportDocument(html, format, "light", data));
      document.documentElement.lang = doc.documentElement.lang;
      document.head.innerHTML = doc.head.innerHTML;
      document.body.innerHTML = doc.body.innerHTML;
      const body = getComputedStyle(document.body);
      const out = { lang: doc.documentElement.lang, wordBreak: body.wordBreak, fontSize: body.fontSize };
      document.documentElement.lang = "";
      document.head.innerHTML = "";
      document.body.innerHTML = "";
      return out;
    };
    const cases: { name: string; html: string; format: "html" | "markdown"; lang: string; keepAll: boolean }[] = [
      {
        name: "an HTML page that says ko",
        html: '<html lang="ko"><body><p>세 번</p></body></html>',
        format: "html",
        lang: "ko",
        keepAll: true,
      },
      {
        name: "an HTML page that says en",
        html: '<html lang="en"><body><p>three</p></body></html>',
        format: "html",
        lang: "en",
        keepAll: false,
      },
      { name: "an untagged page in Hangul", html: "<p>체크아웃마다 git을 세 번 불렀습니다</p>", format: "html", lang: "ko", keepAll: true },
      { name: "Markdown in Hangul", html: "## 결정\n\n세 번 불렀습니다", format: "markdown", lang: "ko", keepAll: true },
      { name: "an untagged page in English", html: "<p>three calls</p>", format: "html", lang: "", keepAll: false },
    ];
    for (const tc of cases) {
      const got = render(tc.html, tc.format);
      expect(got.lang, tc.name).toBe(tc.lang);
      expect(got.wordBreak === "keep-all", tc.name).toBe(tc.keepAll);
      // Body text reads at the size Claude artifacts use.
      expect(got.fontSize, tc.name).toBe("16px");
    }
  });

  it("leaves an HTML page's body to the page", () => {
    const doc = parse(reportDocument("<main>x</main>", "html", "light", data));
    expect(doc.body.classList.contains("rp-prose")).toBe(false);
  });

  // The report pane is often as wide as the window. An HTML page lays out
  // that width itself; only Markdown, which has no layout of its own, gets
  // a centred column with a gutter.
  it.each([
    { format: "html" as const, text: "<main>x</main>", page: "none", body: "none", padding: "0px" },
    { format: "markdown" as const, text: "x", page: "none", body: "720px", padding: "28px" },
  ])("gives a $format report the width $body", (tc) => {
    const doc = parse(reportDocument(tc.text, tc.format, "light", data));
    document.head.innerHTML = doc.head.innerHTML;
    document.body.innerHTML = doc.body.innerHTML;
    document.body.className = doc.body.className;
    const page = getComputedStyle(document.documentElement);
    const body = getComputedStyle(document.body);
    expect(page.maxWidth).toBe(tc.page);
    expect(body.maxWidth).toBe(tc.body);
    expect(body.paddingLeft).toBe(tc.padding);
    document.head.innerHTML = "";
    document.body.innerHTML = "";
    document.body.className = "";
  });

  it("puts the policy first, then Redpact's styles and bridge, then the agent's styles", () => {
    const doc = parse(reportDocument("<style>p{}</style><p>x</p>", "html", "dark", data));
    const head = [...doc.head.children];
    expect(head[0].getAttribute("http-equiv")).toBe("Content-Security-Policy");
    expect(head[0].getAttribute("content")).toBe(REPORT_CSP);
    const ours = head.findIndex((e) => e.tagName === "STYLE" && e.hasAttribute("data-redpact"));
    const bridge = head.findIndex((e) => e.tagName === "SCRIPT" && e.hasAttribute("data-redpact"));
    const agent = head.findIndex((e) => e.tagName === "STYLE" && !e.hasAttribute("data-redpact"));
    expect(ours).toBeGreaterThan(0);
    expect(bridge).toBeGreaterThan(ours);
    expect(agent).toBeGreaterThan(bridge);
    expect(doc.documentElement.dataset.theme).toBe("dark");
    // Links go through the bridge: the frame may open no window itself.
    expect(doc.querySelector("base")).toBeNull();
  });

  it("loads libraries and fonts from the hosts Claude artifacts allow, and sends nothing out", () => {
    const directives = new Map(REPORT_CSP.split("; ").map((d) => [d.split(" ")[0], d.split(" ").slice(1)] as const));
    expect(directives.get("default-src")).toEqual(["'none'"]);
    expect(directives.get("script-src")).toEqual(
      expect.arrayContaining([
        "'unsafe-inline'",
        "https://cdnjs.cloudflare.com",
        "https://cdn.jsdelivr.net/npm/",
        "https://unpkg.com",
        "https://cdn.tailwindcss.com",
      ]),
    );
    expect(directives.get("style-src")).toEqual(["'unsafe-inline'", "https://fonts.googleapis.com"]);
    expect(directives.get("font-src")).toEqual(["data:", "https://fonts.gstatic.com"]);
    // Nothing the page could carry data out with: no remote images or media,
    // no fetch, no host wildcard.
    expect(directives.get("img-src")).toEqual(["data:", "blob:"]);
    expect(directives.get("media-src")).toEqual(["data:", "blob:"]);
    expect(directives.has("connect-src")).toBe(false);
    expect(REPORT_CSP).not.toMatch(/https?:(;|\s|$)|\*/);
  });

  it("hands the page Redpact's data without letting it close the script", () => {
    const tricky: ReportData = { ...data, changes: [{ ...data.changes![0], path: "</script><b>x" }] };
    const doc = parse(reportDocument("<p>x</p>", "html", "light", tricky));
    const bridge = doc.head.querySelector("script[data-redpact]")!.textContent!;
    expect(bridge).toContain("\\u003c/script>\\u003cb>x");
    expect(doc.querySelector("b")).toBeNull();
  });

  it("sends a bridge that runs on its own in the page", () => {
    const doc = parse(reportDocument("<p>x</p>", "html", "light", data));
    const source = doc.head.querySelector("script[data-redpact]")!.textContent!;
    const page = document.implementation.createHTMLDocument("");
    const win = { document: page, parent: { postMessage: () => {} }, addEventListener: () => {} } as unknown as Window & {
      redpact?: ReportData;
    };
    new Function("window", source)(win);
    expect(win.redpact?.version).toBe(2);
    expect(win.redpact?.changes?.[0].path).toBe("a.ts");
  });

  it("drops what could frame other pages, send forms or replace the policy", () => {
    const text = [
      "<html><head><meta http-equiv='Content-Security-Policy' content=\"default-src *\"><meta http-equiv='refresh' content='0;url=https://example.com'>",
      "<link rel='stylesheet' href='https://example.com/a.css'><base href='https://example.com/'></head>",
      "<body><p>kept</p><iframe src='https://example.com'></iframe><object data='x'></object><embed src='x'>",
      "<form action='https://example.com'><input name='q'></form><button>Toggle</button></body></html>",
    ].join("");
    const doc = parse(reportDocument(text, "html", "light", data));
    expect(doc.querySelector("p")?.textContent).toBe("kept");
    for (const tag of ["iframe", "object", "embed", "form", "base"]) {
      expect(doc.querySelector(tag), tag).toBeNull();
    }
    // A stylesheet link stays for Google Fonts; the policy decides what loads.
    expect(doc.querySelector("link")?.getAttribute("href")).toBe("https://example.com/a.css");
    expect([...doc.querySelectorAll("meta[http-equiv]")].map((m) => m.getAttribute("content"))).toEqual([REPORT_CSP]);
    // Controls stay: the page can be used, not only read.
    expect(doc.querySelector("button")?.textContent).toBe("Toggle");
  });
});
