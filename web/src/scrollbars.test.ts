import { expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { join } from "node:path";

const styles = readFileSync(join(__dirname, "model/scrollbars.css"), "utf8");

it("keeps a visible scrollbar thumb that can expand inside its hit area", () => {
  expect(styles).toContain("::-webkit-scrollbar-thumb:hover");
  expect(styles).toContain("scrollbar-color: auto");
  expect(styles).toContain("scrollbar-width: auto");
  expect(styles).toContain("background-clip: padding-box");
});
