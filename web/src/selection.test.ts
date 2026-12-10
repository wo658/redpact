import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, it } from "vitest";

// A picked row in the focused list is blue and turns its text white by
// setting --text. A row rule that forces `color: inherit !important` beats
// that, because an important declaration wins over every normal one, so the
// row's name stays dark on blue. Rows take their colour from --text instead.

const kit = readFileSync(join(__dirname, "kit.css"), "utf8");

// rule returns the body of the first top-level-looking rule for selector.
function rule(css: string, selector: string): string {
  const at = css.search(new RegExp(`^\\s*${selector.replace(/\./g, "\\.")}\\s*\\{`, "m"));
  expect(at).toBeGreaterThanOrEqual(0);
  return css.slice(css.indexOf("{", at) + 1, css.indexOf("}", at));
}

it("lets a picked row's white text through", () => {
  expect(kit).not.toMatch(/color:\s*inherit\s*!important/);
  expect(rule(kit, ".list-row")).toMatch(/color:\s*var\(--text\)/);
});
