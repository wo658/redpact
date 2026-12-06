import { readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { describe, expect, it } from "vitest";

// The folder rules from web/README.md, checked on every relative import:
//
//   model     pure functions: imports only api types
//   api       the runtime contract: imports nothing above it
//   ui        shared parts: api types, model, other ui
//   features  one folder each; a feature never imports another, except
//             shell, which composes them
//   mock      dev data behind the api.Client interface; only main.tsx and
//             tests load it

const root = resolve(__dirname);

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    return statSync(p).isDirectory() ? files(p) : /\.tsx?$/.test(name) && !name.endsWith(".d.ts") ? [p] : [];
  });
}

// Where a file sits: "model", "api", "ui", "mock", "features/<name>", or "root".
function area(file: string): string {
  const [top, sub] = relative(root, file).split("/");
  if (top === "features") {
    return `features/${sub}`;
  }
  return ["model", "api", "ui", "mock"].includes(top) ? top : "root";
}

function imports(file: string): { target: string; typeOnly: boolean }[] {
  const src = readFileSync(file, "utf8");
  return [...src.matchAll(/^import\s+(type\s+)?[^"']*["'](\.{1,2}\/[^"']+)["']/gm)].map((m) => ({
    target: resolve(dirname(file), m[2]),
    typeOnly: Boolean(m[1]),
  }));
}

function violation(from: string, to: string, typeOnly: boolean, isTest: boolean): string | null {
  if (from === to) {
    return null;
  }
  const toTop = to.split("/")[0];
  if (to === "mock" && from !== "root" && !isTest) {
    return "only main.tsx and tests load the mock";
  }
  switch (from.split("/")[0]) {
    case "model":
      return to === "api" && typeOnly ? null : "model imports only api types";
    case "api":
      return "api imports nothing above it";
    case "ui":
      return to === "model" || (to === "api" && typeOnly) ? null : "ui imports only api types, model and ui";
    case "features":
      if (toTop === "features" && from !== "features/shell") {
        return `${from} imports ${to}; only shell composes features`;
      }
      return toTop === "root" ? `${from} imports from the app root` : null;
    case "mock":
      return toTop === "features" || toTop === "ui" ? "mock imports no UI" : null;
    default:
      return null;
  }
}

describe("folder rules", () => {
  it("flags the imports the rules forbid", () => {
    expect(violation("features/tests", "features/graph", true, false)).toMatch(/only shell/);
    expect(violation("features/shell", "features/graph", false, false)).toBeNull();
    expect(violation("model", "ui", false, false)).toMatch(/model/);
    expect(violation("model", "api", true, false)).toBeNull();
    expect(violation("ui", "features/tests", false, false)).toMatch(/ui imports/);
    expect(violation("features/shell", "mock", false, false)).toMatch(/mock/);
    expect(violation("features/shell", "mock", false, true)).toBeNull();
  });

  it("holds for every import in src", () => {
    const found: string[] = [];
    for (const file of files(root)) {
      const isTest = /\.test\.tsx?$/.test(file);
      for (const imp of imports(file)) {
        const why = violation(area(file), area(imp.target + ".ts"), imp.typeOnly, isTest);
        if (why) {
          found.push(`${relative(root, file)} → ${relative(root, imp.target)}: ${why}`);
        }
      }
    }
    expect(found).toEqual([]);
  });
});
