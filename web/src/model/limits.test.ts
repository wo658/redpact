import { describe, expect, it } from "vitest";
import type { RoleLimits } from "../api/types";
import { limitsRow } from "./limits";

const gitReads = ["Bash(git diff:*)", "Bash(git status:*)", "Bash(git log:*)", "Bash(git show:*)"];
const fileTools = ["Read", "Grep", "Glob", "Edit", "Write", ...gitReads];
const role = (over: Partial<RoleLimits>): RoleLimits => ({
  role: "merge",
  writes: "worktree",
  tools: fileTools,
  denied: ["WebFetch", "WebSearch"],
  network: "none",
  ...over,
});

describe("limitsRow", () => {
  it.each([
    [
      "merge: file tools and Git reads, and Redpact commits",
      role({}),
      {
        writes: "Its worktree",
        tools: [{ text: "File tools" }, { text: "git diff/status/log/show", code: true }],
        commits: true,
        network: "None",
        time: "30 min",
      },
    ],
    [
      "infra: its extra command, and the socket",
      role({ role: "infra", tools: [...fileTools, "Bash(redpact stack check:*)"], network: "socket" }),
      {
        writes: "Its worktree",
        tools: [{ text: "File tools" }, { text: "git diff/status/log/show", code: true }, { text: "redpact stack check", code: true }],
        commits: true,
        network: "Redpact's socket only",
        time: "30 min",
      },
    ],
    [
      "ask: read tools by name, writes nothing",
      role({ role: "ask", writes: "nothing", tools: ["Read", "Grep", "Glob", ...gitReads] }),
      {
        writes: "Nothing",
        tools: [
          { text: "Read", code: true },
          { text: "Grep", code: true },
          { text: "Glob", code: true },
          { text: "git diff/status/log/show", code: true },
        ],
        commits: false,
        network: "None",
        time: "30 min",
      },
    ],
    [
      "a lone Git read keeps its name",
      role({ role: "ask", writes: "nothing", tools: ["Bash(git log:*)"] }),
      { writes: "Nothing", tools: [{ text: "git log", code: true }], commits: false, network: "None", time: "30 min" },
    ],
  ])("%s", (_, r, want) => {
    expect(limitsRow(r, 30)).toEqual(want);
  });
});
