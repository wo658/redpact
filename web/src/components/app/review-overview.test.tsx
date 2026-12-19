import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { StatusAnswer } from "@/api/generated/api";
import { ReviewOverview } from "./review-overview";
import type { Tree } from "./navigation";

afterEach(cleanup);

const tree = { checkoutId: "c1", repoId: "r1", repo: "web", branch: "feat/login", title: "feat: login" } as Tree;

function overview(session?: Pick<StatusAnswer, "services" | "warning">) {
  render(<ReviewOverview tree={tree} title="" base="main" tests={0} open={vi.fn()} loading={false} view={null} session={session} />);
  return screen.queryByRole("region", { name: "Running services" });
}

const cases: { name: string; session: Pick<StatusAnswer, "services" | "warning">; want: string[] }[] = [
  {
    name: "lists each running service with its published ports",
    session: { services: { redis: { 6379: "127.0.0.1:55002" }, postgres: { 5432: "127.0.0.1:55001" } } },
    want: ["postgres", "5432", "127.0.0.1:55001", "redis", "6379", "127.0.0.1:55002"],
  },
  { name: "says none run when the session keeps none", session: { services: {} }, want: ["None running"] },
  { name: "says none run when the answer has no services", session: {}, want: ["None running"] },
  {
    name: "says the services could not be listed",
    session: { warning: "cannot list session services: engine down" },
    want: ["Couldn’t list services"],
  },
];

it.each(cases)("$name", ({ session, want }) => {
  const section = overview(session);
  expect(section).not.toBeNull();
  const text = section!.textContent ?? "";
  let at = -1;
  for (const part of want) {
    const next = text.indexOf(part, at + 1);
    expect(next, part + " in " + text).toBeGreaterThan(at);
    at = next;
  }
});

it("shows no services section before the status is read", () => {
  expect(overview(undefined)).toBeNull();
});
