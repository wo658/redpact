import { parseDiff } from "react-diff-view";
import { describe, expect, it } from "vitest";
import { languageFor, toUnifiedDiff } from "./unifiedDiff";

describe("toUnifiedDiff", () => {
  it("writes a modified file that react-diff-view parses back with the same changes", () => {
    const text = toUnifiedDiff({ path: "src/a.kt", status: "modified", old: ["1", "2", "3"], new: ["1", "two", "3", "4"] });
    const [file] = parseDiff(text);
    expect(file.type).toBe("modify");
    expect(file.newPath).toBe("src/a.kt");
    const changes = file.hunks.flatMap((h) => h.changes);
    expect(changes.filter((c) => c.type === "insert").map((c) => c.content)).toEqual(["two", "4"]);
    expect(changes.filter((c) => c.type === "delete").map((c) => c.content)).toEqual(["2"]);
  });

  it("writes a new file as an add", () => {
    const [file] = parseDiff(toUnifiedDiff({ path: "db/V1.sql", status: "added", old: null, new: ["create table t ();"] }));
    expect(file.type).toBe("add");
    expect(file.hunks[0].changes.map((c) => c.type)).toEqual(["insert"]);
  });

  it("writes a deleted file as a delete", () => {
    const [file] = parseDiff(toUnifiedDiff({ path: "old.kt", status: "deleted", old: ["x"], new: null }));
    expect(file.type).toBe("delete");
  });
});

describe("languageFor", () => {
  it("maps file names to highlighter languages", () => {
    expect(languageFor("src/a.kt")).toBe("kotlin");
    expect(languageFor("build.gradle.kts")).toBe("kotlin");
    expect(languageFor("db/V1__x.sql")).toBe("sql");
    expect(languageFor("config/application.yml")).toBe("yaml");
    expect(languageFor("README.md")).toBe("markdown");
    expect(languageFor(".gitignore")).toBeUndefined();
  });
});
