import { describe, expect, it } from "vitest";
import { parseRoute, routeHref, type Route } from "./route";

describe("routes", () => {
  const cases: [string, Route][] = [
    ["#/history/commit/repo/worktree/co", { page: "history", tab: "commit", repo: "repo", checkout: "co" }],
    ["#/work/co-1/report", { page: "work", checkout: "co-1", tab: "report" }],
    ["#/work/co-1/tests", { page: "work", checkout: "co-1", tab: "tests" }],
    ["#/work/co-1/changes", { page: "work", checkout: "co-1", tab: "changes" }],
    ["#/work/co-1/changes/web%2Fsrc%2Fa.ts", { page: "work", checkout: "co-1", tab: "changes", file: "web/src/a.ts" }],
    ["#/history/commit", { page: "history", tab: "commit" }],
    ["#/history/changes", { page: "history", tab: "changes" }],
    ["#/history/tree", { page: "history", tab: "tree" }],
    ["#/agents/runs", { page: "agents", tab: "runs" }],
    ["#/agents/skills", { page: "agents", tab: "skills" }],
    ["#/agents/permissions", { page: "agents", tab: "permissions" }],
    ["#/infra/services", { page: "infra", tab: "services" }],
    ["#/infra/architecture", { page: "infra", tab: "architecture" }],
    ["#/settings/repository", { page: "settings", tab: "repository" }],
    ["#/settings/app", { page: "settings", tab: "app" }],
    ["#/setup", { page: "setup" }],
    ["#/setup/co-1", { page: "setup", checkout: "co-1" }],
  ];

  it.each(cases)("reads and writes %s", (hash, route) => {
    expect(parseRoute(hash)).toEqual(route);
    expect(routeHref(route)).toBe(hash);
  });

  it("opens the requested graph commit", () => {
    expect(parseRoute("#/history/commit/repo/abc123")).toEqual({ page: "history", tab: "commit", repo: "repo", sha: "abc123" });
  });

  it.each([
    ["#/inbox", { page: "history", tab: "changes" }],
    ["", { page: "history", tab: "changes" }],
    ["#/", { page: "history", tab: "changes" }],
    ["#/nowhere", { page: "history", tab: "changes" }],
    ["#/work/co-1", { page: "work", checkout: "co-1", tab: "report" }],
    ["#/work/co-1/deliver", { page: "work", checkout: "co-1", tab: "report" }],
    ["#/work", { page: "history", tab: "changes" }],
    ["#/history", { page: "history", tab: "changes" }],
    ["#/agents", { page: "agents", tab: "runs" }],
    ["#/infra", { page: "infra", tab: "services" }],
    ["#/settings", { page: "settings", tab: "repository" }],
    ["#/work/a%2Fb/tests", { page: "work", checkout: "a/b", tab: "tests" }],
    // Only the Diff tab opens on a file.
    ["#/work/co-1/tests/a.ts", { page: "work", checkout: "co-1", tab: "tests" }],
  ])("reads %j with defaults", (hash, route) => {
    expect(parseRoute(hash)).toEqual(route);
  });

  it("escapes a checkout id", () => {
    expect(routeHref({ page: "work", checkout: "a/b", tab: "tests" })).toBe("#/work/a%2Fb/tests");
  });
});
