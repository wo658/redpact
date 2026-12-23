import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { StatusAnswer } from "@/api/generated/api";
import { ReviewOverview } from "./review-overview";
import type { Tree } from "./navigation";

afterEach(cleanup);

const tree = { checkoutId: "c1", repoId: "r1", repo: "web", branch: "feat/login", title: "feat: login" } as Tree;

type Session = Pick<StatusAnswer, "services" | "stoppedServices" | "warning">;

function page(session?: Session, onStartServices = vi.fn(async () => {})) {
  return (
    <ReviewOverview
      tree={tree}
      title=""
      base="main"
      tests={0}
      open={vi.fn()}
      loading={false}
      view={null}
      session={session}
      onStartServices={onStartServices}
    />
  );
}

function overview(session?: Session) {
  render(page(session));
  return screen.queryByRole("region", { name: "Services" });
}

const cases: { name: string; session: Session; want: string[] }[] = [
  {
    name: "lists each running service with its published ports",
    session: { services: { redis: { 6379: "127.0.0.1:55002" }, postgres: { 5432: "127.0.0.1:55001" } } },
    want: ["postgres", "5432", "127.0.0.1:55001", "redis", "6379", "127.0.0.1:55002"],
  },
  {
    name: "lists stopped services among the running ones",
    session: { services: { redis: { 6379: "127.0.0.1:55002" } }, stoppedServices: ["postgres"] },
    want: ["Start", "postgres", "Stopped", "redis", "127.0.0.1:55002"],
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

it.each([
  { state: "stopped", want: "Stopped", buttons: ["Start"] },
  { state: "starting", want: "Starting", buttons: ["Stop"] },
  { state: "running", url: "http://127.0.0.1:55009", want: "127.0.0.1:55009", buttons: ["Restart", "Stop"] },
  { state: "failed", detail: "the build exited with code 2", want: "the build exited with code 2", buttons: ["Start"] },
] as const)("shows the worktree's app when $state", async ({ want, buttons, ...app }) => {
  const onApp = vi.fn(async () => {});
  render(
    <ReviewOverview
      tree={tree}
      title=""
      base="main"
      tests={0}
      open={vi.fn()}
      loading={false}
      app={{ declared: true, ...app }}
      onApp={onApp}
    />,
  );
  const section = screen.getByRole("region", { name: "App" });
  expect(section.textContent).toContain(want);
  expect([...section.querySelectorAll("button")].map((b) => b.textContent)).toEqual(buttons);
  fireEvent.click(screen.getByRole("button", { name: buttons[0] }));
  await waitFor(() => expect(onApp).toHaveBeenCalledWith(buttons[0] === "Stop" ? "stop" : "start"));
});

it("shows no app section for a repository without an app", () => {
  render(
    <ReviewOverview
      tree={tree}
      title=""
      base="main"
      tests={0}
      open={vi.fn()}
      loading={false}
      app={{ declared: false, state: "stopped" }}
    />,
  );
  expect(screen.queryByRole("region", { name: "App" })).toBeNull();
});

it("shows no services section before the status is read", () => {
  expect(overview(undefined)).toBeNull();
});

it.each([
  { port: 8080, host: "127.0.0.1", href: "http://localhost:55001", target: "_blank" },
  { port: 8080, host: "192.168.0.5", href: "http://192.168.0.5:55001", target: "_blank" },
  { port: 3306, host: "127.0.0.1", href: "mysql://127.0.0.1:55001", target: null },
  { port: 5432, host: "127.0.0.1", href: "postgresql://127.0.0.1:55001", target: null },
  { port: 6379, host: "127.0.0.1", href: "redis://127.0.0.1:55001", target: null },
  { port: 27017, host: "127.0.0.1", href: "mongodb://127.0.0.1:55001", target: null },
])("opens port $port at $host with $href", ({ port, host, href, target }) => {
  vi.stubGlobal("location", { hostname: "127.0.0.1" });
  overview({ services: { svc: { [port]: host + ":55001" } } });
  const link = screen.getByRole("link", { name: host + ":55001" });
  expect(link.getAttribute("href")).toBe(href);
  expect(link.getAttribute("target")).toBe(target);
  vi.unstubAllGlobals();
});

it("copies an address", async () => {
  const writeText = vi.fn(async () => {});
  vi.stubGlobal("navigator", { clipboard: { writeText } });
  overview({ services: { redis: { 6379: "127.0.0.1:55002" } } });
  fireEvent.click(screen.getByRole("button", { name: "Copy 127.0.0.1:55002" }));
  await waitFor(() => expect(writeText).toHaveBeenCalledWith("127.0.0.1:55002"));
  vi.unstubAllGlobals();
});

it("offers no start while every service runs", () => {
  overview({ services: { redis: { 6379: "127.0.0.1:55002" } } });
  expect(screen.queryByRole("button", { name: "Start" })).toBeNull();
});

it("stays pending until the status read after the start", async () => {
  let finish = () => {};
  const start = vi.fn(() => new Promise<void>((resolve) => (finish = resolve)));
  const stopped = { stoppedServices: ["redis"] };
  const { rerender } = render(page(stopped, start));
  fireEvent.click(screen.getByRole("button", { name: "Start" }));
  const pending = await screen.findByRole("button", { name: "Starting…" });
  expect(pending.hasAttribute("disabled")).toBe(true);
  // A poll before the start ended still says stopped.
  const polled = { stoppedServices: ["redis"] };
  rerender(page(polled, start));
  finish();
  await Promise.resolve();
  expect(screen.getByRole("button", { name: "Starting…" })).toBeDefined();
  rerender(page({ services: { redis: { 6379: "127.0.0.1:55900" } } }, start));
  expect(screen.getByText("127.0.0.1:55900")).toBeDefined();
  expect(screen.queryByRole("button", { name: /Start/ })).toBeNull();
  // Stopped again later: a new start is offered.
  rerender(page({ stoppedServices: ["redis"] }, start));
  expect(screen.getByRole("button", { name: "Start" })).toBeDefined();
  expect(start).toHaveBeenCalledTimes(1);
});

it.each([
  ["busy", "This worktree is in use. Try again in a moment."],
  ["docker_unavailable", "Docker isn’t reachable."],
  ["not_ready", "Couldn’t start every service."],
])("says why a start failed: %s", async (code, message) => {
  render(
    page(
      { stoppedServices: ["redis"] },
      vi.fn(() => Promise.reject(Object.assign(new Error("refused"), { code }))),
    ),
  );
  fireEvent.click(screen.getByRole("button", { name: "Start" }));
  await waitFor(() => expect(screen.getByRole("alert").textContent).toBe(message));
  expect(screen.getByRole("button", { name: "Start" }).hasAttribute("disabled")).toBe(false);
});
