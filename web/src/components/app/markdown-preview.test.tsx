import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { FileViewer } from "./git-graph";

afterEach(cleanup);

function open(text: string, path = "README.md") {
  const read = async (url: string) => (url.endsWith("/tree") ? { paths: [path] } : { lines: text.split("\n") });
  render(<FileViewer read={read} path="repos/demo/commits/abc" />);
  return screen.findByRole("region", { name: "File contents" });
}

it("shows a Markdown file rendered and switches to its source", async () => {
  const region = await open("# Waitlist\n\n- [x] Alerts\n  - Batched\n\n| Seat | Open |\n| --- | --- |\n| A | 2 |");
  expect(await screen.findByRole("heading", { name: "Waitlist" })).toBeDefined();
  expect(screen.getByRole<HTMLInputElement>("checkbox").checked).toBe(true);
  expect(within(within(region).getAllByRole("listitem")[0]).getByRole("listitem").textContent).toBe("Batched");
  expect(screen.getByRole("cell", { name: "2" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Show source" }));
  expect(screen.queryByRole("heading", { name: "Waitlist" })).toBeNull();
  expect(screen.getByRole("button", { name: "Line 1" }).parentElement?.textContent).toContain("# Waitlist");
  fireEvent.click(screen.getByRole("button", { name: "Show preview" }));
  expect(screen.getByRole("heading", { name: "Waitlist" })).toBeDefined();
});

it("keeps a file's HTML as text and loads nothing it links to", async () => {
  const region = await open(
    '<script>alert(1)</script>\n\n![Badge](https://example.com/a.png)\n\n[Bad](javascript:alert) [Guide](docs/guide.md) [Site](https://example.com)\n\n<img src="https://example.com/b.png">',
  );
  await screen.findByText(/Badge/);
  expect(region.querySelector("script, section img")).toBeNull();
  expect(region.textContent).toContain("<script>alert(1)</script>");
  expect(region.textContent).toContain("Guide");
  expect(screen.getAllByRole("link").map((link) => link.getAttribute("href"))).toEqual(["https://example.com"]);
});

it("sets front matter apart and highlights fenced code", async () => {
  const region = await open("---\nname: demo\n---\n\n# Skill\n\n```ts\nconst count = 2\n```");
  await screen.findByRole("heading", { name: "Skill" });
  expect(region.querySelector("pre")?.textContent).toBe("name: demo");
  expect(screen.getAllByRole("heading").map((item) => item.textContent)).toEqual(["README.md", "Skill"]);
  expect(screen.getByText("const").className).toContain("keyword");
});

it("offers no preview for other files", async () => {
  await open("# comment", "run.sh");
  expect(await screen.findByRole("button", { name: "Line 1" })).toBeDefined();
  expect(screen.queryByRole("button", { name: "Show source" })).toBeNull();
});
