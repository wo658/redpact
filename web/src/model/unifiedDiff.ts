import type { FileChange } from "../api/types";
import { lineDiff } from "./diff";

// toUnifiedDiff writes a file change as git's unified diff text, which the
// diff viewer (react-diff-view) parses. The runtime will send this text
// directly; the mock builds it from the two versions of the file.
export function toUnifiedDiff(change: FileChange): string {
  const p = change.path;
  const header =
    change.status === "added"
      ? [`diff --git a/${p} b/${p}`, "new file mode 100644", "index 0000000..1111111", "--- /dev/null", `+++ b/${p}`]
      : change.status === "deleted"
        ? [`diff --git a/${p} b/${p}`, "deleted file mode 100644", "index 1111111..0000000", `--- a/${p}`, "+++ /dev/null"]
        : [`diff --git a/${p} b/${p}`, "index 1111111..2222222 100644", `--- a/${p}`, `+++ b/${p}`];
  const hunks = lineDiff(change.old, change.new).flatMap((h) => {
    const oldCount = h.lines.filter((l) => l.kind !== "add").length;
    const newCount = h.lines.filter((l) => l.kind !== "del").length;
    return [
      `@@ -${h.oldStart},${oldCount} +${h.newStart},${newCount} @@`,
      ...h.lines.map((l) => (l.kind === "add" ? "+" : l.kind === "del" ? "-" : " ") + l.text),
    ];
  });
  return [...header, ...hunks].join("\n") + "\n";
}

const languages: Record<string, string> = {
  go: "go",
  js: "javascript",
  json: "json",
  kt: "kotlin",
  kts: "kotlin",
  md: "markdown",
  sql: "sql",
  ts: "typescript",
  tsx: "tsx",
  yaml: "yaml",
  yml: "yaml",
};

// languageFor picks the syntax highlighter language for a file name.
export function languageFor(path: string): string | undefined {
  const name = path.split("/").pop() ?? "";
  const dot = name.lastIndexOf(".");
  if (dot <= 0) {
    return undefined;
  }
  return languages[name.slice(dot + 1).toLowerCase()];
}
