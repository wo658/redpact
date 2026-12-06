import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Markdown } from "./markdown";

const html = (text: string) => render(<Markdown text={text} />).container;

describe("Markdown", () => {
  it("renders an answer's blocks and inline marks", () => {
    const root = html(
      "## Why\n\nIt **keeps** the `currency`.\n\n- one\n- two\n\n1. first\n\n```kotlin\nval a = 1\n```\n\n> quoted\n\n| a | b |\n|---|---|\n| 1 | 2 |\n",
    );
    expect(root.querySelector("h2")?.textContent).toBe("Why");
    expect(root.querySelector("p strong")?.textContent).toBe("keeps");
    expect(root.querySelector("p code")?.textContent).toBe("currency");
    expect([...root.querySelectorAll("ul > li")].map((li) => li.textContent)).toEqual(["one", "two"]);
    expect(root.querySelector("ol > li")?.textContent).toBe("first");
    expect(root.querySelector("pre code")?.textContent).toBe("val a = 1");
    expect(root.querySelector("blockquote")?.textContent).toBe("quoted");
    expect(root.querySelector("table td")?.textContent).toBe("1");
  });

  it("opens web links in a new tab and keeps other links as text", () => {
    const root = html("[docs](https://example.com/a) and [run](javascript:alert(1))");
    const links = root.querySelectorAll("a");
    expect(links).toHaveLength(1);
    expect(links[0].getAttribute("href")).toBe("https://example.com/a");
    expect(links[0].getAttribute("target")).toBe("_blank");
    expect(links[0].getAttribute("rel")).toBe("noopener noreferrer");
    expect(root.textContent).toContain("run");
  });

  it("shows raw HTML and images as text, never as elements", () => {
    const root = html('<img src=x onerror="alert(1)"> and <b>bold</b>\n\n![chart](https://example.com/c.png)');
    expect(root.querySelector("img")).toBeNull();
    expect(root.querySelector("b")).toBeNull();
    expect(root.textContent).toContain("<b>bold</b>");
    expect(root.textContent).toContain("chart");
  });

  it("keeps code exactly as written", () => {
    expect(html("`a<b & &lt;`").querySelector("code")?.textContent).toBe("a<b & &lt;");
  });
});
