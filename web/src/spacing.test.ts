import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative, resolve } from "node:path";
import { describe, expect, it } from "vitest";

// Spacing sits on a 4px grid so screens line up with each other: every
// padding, margin, gap and inset is a multiple of 4px, or 1px and 2px for
// hairlines and tightly stacked text. Spacing lives in kit.css, not in
// inline styles, so a screen cannot drift from the rest on its own.
//
// A declaration that must leave the grid (centering a hit area, say) ends
// with a comment that starts with "off-grid:" and says why.

const root = resolve(__dirname);

function files(dir: string, ext: RegExp): string[] {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    return statSync(p).isDirectory() ? files(p, ext) : ext.test(name) ? [p] : [];
  });
}

const onGrid = (px: number) => px === 0 || Math.abs(px) === 1 || Math.abs(px) === 2 || px % 4 === 0;

const spacingProp = /^\s*(padding|margin|gap|row-gap|column-gap|inset)(-[a-z-]+)?\s*:\s*([^;]+);(.*)$/;

// offGridCss lists the declarations in a stylesheet whose px values leave the grid.
function offGridCss(css: string): string[] {
  return css.split("\n").flatMap((line, i) => {
    const m = spacingProp.exec(line);
    if (!m || m[4].includes("off-grid:")) {
      return [];
    }
    const bad = [...m[3].matchAll(/(-?\d*\.?\d+)px/g)].map((v) => Number(v[1])).filter((v) => !onGrid(v));
    return bad.length ? [`${i + 1}: ${line.trim()}`] : [];
  });
}

// Tailwind spacing utilities count in quarters of a rem: p-3 is 12px.
const utility = /\b-?(?:p[xytrbl]?|m[xytrbl]?|gap(?:-[xy])?|space-[xy])-(\d+(?:\.\d+)?)\b/g;

describe("spacing", () => {
  it("keeps the app's stylesheets on the 4px grid", () => {
    const found = ["kit.css", "index.css"].flatMap((name) => offGridCss(readFileSync(join(root, name), "utf8")).map((l) => `${name}:${l}`));
    expect(found).toEqual([]);
  });

  it("flags off-grid values", () => {
    expect(offGridCss("  .a {\n    padding: 14px 20px;\n    gap: 8px;\n  }")).toEqual(["2: padding: 14px 20px;"]);
    expect(offGridCss("    margin-inline: -5px; /* off-grid: centers the 9px handle */")).toEqual([]);
  });

  it("keeps spacing out of inline styles and off-grid utilities", () => {
    const found = files(root, /\.tsx$/).flatMap((file) => {
      const src = readFileSync(file, "utf8");
      const name = relative(root, file);
      const inline = [...src.matchAll(/style=\{\{([^}]*)\}\}/g)]
        .filter((m) => /\b(padding\w*|margin\w*|gap|rowGap|columnGap)\s*:\s*(?!\s)(?!"auto")/.test(m[1]))
        .map((m) => `${name}: style={{${m[1].trim()}}}`);
      const utilities = [...src.matchAll(utility)].filter((m) => !onGrid(Number(m[1]) * 4)).map((m) => `${name}: ${m[0]}`);
      return [...inline, ...utilities];
    });
    expect(found).toEqual([]);
  });
});
