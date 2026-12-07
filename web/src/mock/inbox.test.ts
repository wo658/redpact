import { describe, expect, it } from "vitest";
import { createMockClient } from "./client";

describe("mock inbox", () => {
  it("groups the project's work by what it needs, the groups in order", async () => {
    const c = createMockClient();
    const inbox = await c.getInbox("a1c4e9f02b7d");
    expect(inbox.rows.map((r) => [r.branch, r.group, r.reasons[0]?.kind])).toEqual([
      ["feat/order-refund", "needs_you", "review"],
      ["refactor/user-repository", "needs_you", "review"],
      ["fix/payment-timeout", "blocked", "new_failures"],
      ["chore/upgrade-spring", "blocked", "conflict"],
      ["feat/stock-alerts", "blocked", "not_run"],
      ["feat/search-index", "in_progress", "running"],
      ["feat/coupon-api", "in_progress", "queued"],
    ]);
    expect(inbox.counts).toEqual({ needs_you: 2, blocked: 3, in_progress: 2, unsubmitted: 0, idle: 0, done: 0 });
    expect(inbox.rows.every((r) => r.repo === "shop-api")).toBe(true);
  });

  it("carries what the rows' reason lines read: the run under way, how far main moved", async () => {
    const c = createMockClient();
    const rows = (await c.getInbox("a1c4e9f02b7d")).rows;
    const row = (branch: string) => rows.find((r) => r.branch === branch)!;
    expect(row("feat/search-index").run?.tests).toEqual([
      { test: "unit", status: "finished", result: "passed" },
      { test: "api", status: "running" },
    ]);
    expect(row("feat/search-index").reasons.map((r) => r.kind)).toEqual(["running", "uncommitted", "agent_active"]);
    expect(row("refactor/user-repository").reasons).toEqual([{ kind: "review" }, { kind: "base_moved", count: 2 }]);
    expect(row("feat/order-refund").run).toBeNull();
  });

  it("has settings in every repository but web", async () => {
    const c = createMockClient();
    const found = await Promise.all(
      ["a1c4e9f02b7d", "5d0b8e13c6aa", "e72f19c4d830", "9b3a6d2e1f47"].map(async (id) => (await c.getTests(id)).found),
    );
    expect(found).toEqual([true, true, false, true]);
  });

  it("answers an empty inbox for a project without work, and refuses an unknown one", async () => {
    const c = createMockClient();
    expect((await c.getInbox("9b3a6d2e1f47")).rows).toEqual([]);
    await expect(c.getInbox("nope")).rejects.toMatchObject({ code: "not_found" });
  });
});
