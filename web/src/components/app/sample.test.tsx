import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Run } from "@/api/generated/evidence";
import type { Changes } from "@/api/generated/git";
import { App } from "./app";
import { imageUrl } from "./resource";
import { appProps } from "./sample";

beforeEach(() => {
  vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

// redpact.dev serves the demo as static files, so a single call to the
// runtime API leaves it on "Couldn't load projects".
it("runs the demo on sample data without the runtime API", async () => {
  const fetch = vi.fn(() => Promise.reject(new Error("no runtime")));
  vi.stubGlobal("fetch", fetch);
  vi.stubGlobal("EventSource", vi.fn());
  render(<App {...await appProps("mock")} />);
  expect(await screen.findByRole("button", { name: "feat/vacancy-alerts" })).toBeDefined();
  expect(fetch).not.toHaveBeenCalled();
  expect(EventSource).not.toHaveBeenCalled();
});

it("starts the demo's stopped services", async () => {
  const { read, write } = await appProps("mock");
  const signal = new AbortController().signal;
  const status = () => read!("checkouts/search/status", signal) as Promise<{ services?: object; stoppedServices?: string[] }>;
  expect((await status()).stoppedServices).toEqual(["mysql", "redis"]);
  await write!("checkouts/search/services:start", {});
  expect(await status()).toMatchObject({ services: { mysql: { 3306: expect.any(String) }, redis: { 6379: expect.any(String) } } });
  expect((await status()).stoppedServices).toBeUndefined();
});

it("turns the demo's app and services on and off together", async () => {
  const { read, write } = await appProps("mock");
  const signal = new AbortController().signal;
  const state = async () => ({
    app: ((await read!("checkouts/search/app", signal)) as { app: { state: string } }).app.state,
    services: Object.keys(((await read!("checkouts/search/status", signal)) as { services?: object }).services ?? {}),
  });
  await write!("checkouts/search/app:start", {});
  expect(await state()).toEqual({ app: "running", services: ["mysql", "redis"] });
  await write!("checkouts/search/app:stop", {});
  expect(await state()).toEqual({ app: "stopped", services: [] });
});

interface Reported {
  state: string;
  summary: { format: string; text: string };
  facts: { files: object; runId: string };
  versions: { submittedAt: string }[];
}
const signal = new AbortController().signal;
const reported = ["vacancy", "signup", "forecast", "expiry"];

// Runs a report's script the way its frame does, in a pane of the given width.
function open(text: string, width: number) {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(private redraw: () => void) {}
      observe() {
        this.redraw();
      }
    },
  );
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(width);
  document.body.innerHTML = text;
  const before = document.body.textContent;
  new Function(document.querySelector("script")!.textContent!)();
  return before;
}
const values = () => [...document.querySelectorAll("[data-value]")].map((place) => place.textContent);

// The report frame's CSP and the static demo both rule out fetching anything.
it.each(reported)("draws the %s report from its own data", async (id) => {
  const { read } = await appProps("mock");
  const { summary, facts, versions } = (await read!("reports/" + id, signal)) as Reported;
  expect(summary.format).toBe("html");
  expect(summary.text).not.toMatch(/https?:|\bsrc=|url\(|@import/);
  const run = (await read!("runs/" + facts.runId, signal)) as Run;
  expect(run.checkoutId).toBe(id);
  expect(run.startedAt!.slice(0, 10)).toBe(versions.at(-1)!.submittedAt);
  const { files, total } = (await read!("checkouts/" + id + "/changes", signal)) as Changes;
  expect(files.length).toBeGreaterThan(0);
  expect(total).toEqual(facts.files);
  for (const width of [335, 737]) {
    open(summary.text, width);
    const drawn = [...document.querySelectorAll("[data-figure]")].map((box) => box.innerHTML);
    expect(drawn.length).toBeGreaterThan(0);
    for (const svg of drawn) {
      expect(svg).toContain(`<svg aria-hidden="true" width="${width}"`);
      expect(svg).not.toMatch(/NaN|undefined|Infinity/);
    }
  }
});

// The words must hold when the script cannot run, so they may not drift from
// what the script computes from the plotted data.
it.each(reported)("states the numbers the %s report computes", async (id) => {
  const { read } = await appProps("mock");
  const { summary } = (await read!("reports/" + id, signal)) as Reported;
  document.body.innerHTML = summary.text;
  const written = values();
  expect(written.length).toBeGreaterThan(0);
  open(summary.text, 737);
  expect(values()).toEqual(written);
});

// Median ms on main and on the branch, for 1 to 10 families.
it("keeps the trace, the growth chart and the diff's plots on the same numbers", async () => {
  const { read } = await appProps("mock");
  open(((await read!("reports/vacancy", signal)) as Reported).summary.text, 737);
  const [trace, growth] = ["trace", "growth"].map((name) => document.querySelector(`[data-figure="${name}"]`)!);
  const families = document.querySelector<HTMLInputElement>('[data-control="families"]')!;
  const plotted = [];
  for (let count = 1; count <= 10; count++) {
    families.value = String(count);
    families.dispatchEvent(new Event("input"));
    const [, main, branch] = growth.textContent!.match(/at \d+: (\d+) → (\d+) ms/)!;
    expect(trace.textContent).toContain(`${main} ms`);
    expect(trace.getAttribute("aria-label")).toMatch(new RegExp(`notifies ${count}\\..* take ${main} ms.* take ${branch} ms`));
    plotted.push(main + " " + branch);
  }
  expect(plotted).toEqual(["19 15", "31 15", "43 15", "55 15", "67 15", "79 15", "91 15", "104 16", "116 16", "127 16"]);
  const { files } = (await read!("checkouts/vacancy/changes", signal)) as Changes;
  const { oldImage, newImage } = files.find((file) => file.newImage)!;
  expect(decodeURIComponent(oldImage!.blob)).toContain("8 families: 104 ms");
  expect(decodeURIComponent(newImage!.blob)).toContain("8 families: 16 ms");
});

it("carries the demo's pictures inline in the diff", async () => {
  const { read } = await appProps("mock");
  const { files } = (await read!("checkouts/vacancy/changes", signal)) as Changes;
  const picture = files.find((file) => file.newImage)!;
  expect(picture.path).toBe("docs/benchmarks/notify-latency.webp");
  for (const image of [picture.oldImage!, picture.newImage!]) {
    expect(imageUrl("0", image.blob)).toMatch(/^data:image\/svg\+xml,/);
  }
});

it("uses the runtime API outside the demo build", async () => {
  expect(await appProps(undefined)).toEqual({});
});

it("fills every Settings tab of the demo from sample data", async () => {
  const { fireEvent } = await import("@testing-library/react");
  vi.stubGlobal(
    "fetch",
    vi.fn(() => Promise.reject(new Error("no runtime"))),
  );
  vi.stubGlobal("EventSource", vi.fn());
  render(<App {...await appProps("mock")} />);
  await screen.findByRole("button", { name: "feat/vacancy-alerts" });
  fireEvent.click(screen.getByRole("button", { name: "Settings" }));
  expect((await screen.findByRole("combobox", { name: "Base branch of waitlist-api" })).textContent).toBe("Automatic (main)");
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Machine" }));
  expect(await screen.findByText("Up to date")).toBeDefined();
  expect(await screen.findByText("Offer first")).toBeDefined();
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Agents" }));
  expect(await screen.findByText("Claude Code login")).toBeDefined();
  expect(await screen.findByText("Time limit")).toBeDefined();
  expect(await screen.findByText("For you")).toBeDefined();
  expect(screen.queryByRole("alert")).toBeNull();
});
