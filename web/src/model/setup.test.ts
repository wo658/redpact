import { describe, expect, it } from "vitest";
import type { Checkout, Repo, SetupCheck } from "../api/types";
import { checkReport, proposals, questionText, setupCheckout, setupStatus, splitAnswer } from "./setup";

describe("setupStatus", () => {
  it.each([
    ["no repositories", [], null],
    ["every repository set up", [{ found: true }, { found: true }], null],
    ["one without settings", [{ found: true }, { found: false }], { word: "1 repo", tone: "warn" }],
    ["two without settings", [{ found: false }, { found: false }], { word: "2 repos", tone: "warn" }],
  ])("reads %s", (_, tests, want) => {
    expect(setupStatus(tests)).toEqual(want);
  });
});

describe("proposals", () => {
  it("finds every redpact-settings block, trimmed", () => {
    const text = 'Try this:\n\n```redpact-settings\n{"tests": []}\n```\n\nor\n```redpact-settings\n{"tests": [1]}\n```';
    expect(proposals(text)).toEqual(['{"tests": []}', '{"tests": [1]}']);
  });

  it("leaves other code blocks alone", () => {
    expect(proposals('```json\n{"tests": []}\n```')).toEqual([]);
  });
});

describe("splitAnswer", () => {
  it("cuts an answer into prose and proposals in order", () => {
    const text = 'Here:\n```redpact-settings\n{"a": 1}\n```\nThen check it.';
    expect(splitAnswer(text)).toEqual([
      { kind: "text", text: "Here:\n" },
      { kind: "settings", text: '{"a": 1}' },
      { kind: "text", text: "\nThen check it." },
    ]);
  });

  it("keeps an answer without proposals whole", () => {
    expect(splitAnswer("Just words.")).toEqual([{ kind: "text", text: "Just words." }]);
  });
});

describe("setupCheckout", () => {
  const repo: Repo = { id: "r1", projectId: "p", name: "web", path: "/src/web", base: "main" };
  const co = (id: string, over: Partial<Checkout>) => ({ id, repoId: "r1", path: `/wt/${id}`, branch: `feat/${id}`, ...over }) as Checkout;

  it.each([
    ["the repository's own folder first", [co("a", {}), co("b", { path: "/src/web" })], "b"],
    ["then a worktree on the base branch", [co("a", {}), co("b", { branch: "main" })], "b"],
    ["then any worktree of the repository", [co("x", { repoId: "r2" }), co("a", {})], "a"],
    ["none when the runtime knows no worktree of it", [co("x", { repoId: "r2" })], undefined],
  ])("picks %s", (_, list, want) => {
    expect(setupCheckout(repo, list)?.id).toBe(want);
  });
});

describe("checkReport", () => {
  it("turns a failed check into a follow-up with the end of each failing log", () => {
    const r: SetupCheck = {
      ok: true,
      state: "failing",
      tests: [
        { name: "unit", command: "npm test", result: "passed", exitCode: 0, logTail: "ok" },
        { name: "e2e", command: "npx playwright test", result: "failed", exitCode: 1, logTail: "Error: ERR_CONNECTION_REFUSED" },
      ],
      warnings: ["e2e has no app"],
    };
    const text = checkReport(1, r);
    expect(text).toContain("Check of proposal 1: failing");
    expect(text).toContain("e2e (`npx playwright test`): failed, exit 1");
    expect(text).toContain("ERR_CONNECTION_REFUSED");
    expect(text).not.toContain("unit (");
    expect(text).toContain("Warning: e2e has no app");
  });
});

describe("questionText", () => {
  it("shows a sent-back check without its logs", () => {
    const text =
      "Check of proposal 1: failing.\n- e2e (`x`): failed, exit 1\n```\nError: refused\n```\nFix the proposal, or tell me what I need to do.";
    expect(questionText(text)).toBe("Check of proposal 1: failing.\n- e2e (`x`): failed, exit 1");
  });

  it("keeps any other question whole", () => {
    expect(questionText("Add a lint test\n```\nx\n```")).toBe("Add a lint test\n```\nx\n```");
  });
});
