import { describe, expect, it } from "vitest";
import type { AgentRecord } from "../api/types";
import { conversations, endText, working } from "./agents";

const rec = (id: string, over: Partial<AgentRecord>): AgentRecord => ({
  id,
  checkoutId: "c1",
  role: "ask",
  cli: "claude",
  signIn: "login",
  state: "exited",
  startedAt: "2026-12-03T09:00:00Z",
  endedAt: null,
  exitCode: 0,
  ...over,
});

describe("conversations", () => {
  it("groups questions by session, newest conversation first, turns oldest first", () => {
    const list = [
      rec("4", { session: "b", startedAt: "2026-12-03T09:30:00Z" }),
      rec("3", { role: "merge", startedAt: "2026-12-03T09:20:00Z" }),
      rec("2", { session: "a", startedAt: "2026-12-03T09:10:00Z" }),
      rec("1", { session: "a", startedAt: "2026-12-03T09:00:00Z" }),
      rec("0", { session: "c", startedAt: "2026-12-03T08:00:00Z" }),
    ];
    const got = conversations(list).map((c) => [c.session, c.turns.map((t) => t.id)]);
    expect(got).toEqual([
      ["b", ["4"]],
      ["a", ["1", "2"]],
      ["c", ["0"]],
    ]);
  });

  it("is empty without ask agents", () => {
    expect(conversations([rec("1", { role: "merge" })])).toEqual([]);
  });
});

describe("working and endText", () => {
  it("finds the running agent of any role", () => {
    expect(working([rec("1", {}), rec("2", { role: "merge", state: "running" })])?.id).toBe("2");
    expect(working([rec("1", {})])).toBeUndefined();
  });

  it("says why an answer ended early", () => {
    expect(endText(rec("1", {}))).toBe("");
    expect(endText(rec("1", { state: "failed", exitCode: null }))).toBe("The answer was stopped.");
    expect(endText(rec("1", { state: "failed", exitCode: 2 }))).toBe("The agent ended with exit code 2.");
    expect(endText(rec("1", { state: "not_signed_in" }))).toContain("sign in");
  });
});

describe("conversations of a role", () => {
  it("keeps setup conversations apart from review ones", () => {
    const list = [rec("2", { role: "setup", session: "s" }), rec("1", { session: "a" })];
    expect(conversations(list, "setup").map((c) => c.session)).toEqual(["s"]);
    expect(conversations(list).map((c) => c.session)).toEqual(["a"]);
  });
});
