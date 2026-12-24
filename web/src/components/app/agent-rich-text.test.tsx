import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { AgentRichText } from "./agent-rich-text";

afterEach(cleanup);

it.each([
  ["bold", "Uses **placesOf** here", "placesOf", "STRONG"],
  ["code", "See `first-use.tsx:85`", "first-use.tsx:85", "CODE"],
  ["quote", "> as asked", "as asked", "BLOCKQUOTE"],
  ["fenced code", "```go\nif **x** {\n  y()\n}\n```", /if \*\*x\*\* \{\s+y\(\)/, "CODE"],
  ["an unclosed fence", "```\nstill code", "still code", "CODE"],
])("renders %s", (_name, content, text, tag) => {
  render(<AgentRichText content={content} />);
  expect(screen.getByText(text).tagName).toBe(tag);
});

it("drops the marks of lists and headings", () => {
  const { container } = render(<AgentRichText content={"## Why\n- first\n2. second"} />);
  expect(container.textContent).toBe("Whyfirst2.second");
});

it("keeps HTML as text", () => {
  const { container } = render(<AgentRichText content={"<img src=x onerror=alert(1)>"} />);
  expect(container.querySelector("img")).toBeNull();
  expect(container.textContent).toContain("<img");
});
