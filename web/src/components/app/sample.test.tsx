import { cleanup, render, screen } from "@testing-library/react";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { App } from "./app";
import { appProps } from "./sample";

beforeEach(() => {
  vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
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

it("uses the runtime API outside the demo build", async () => {
  expect(await appProps(undefined)).toEqual({});
});

it("builds the demo in mock mode", () => {
  const scripts = JSON.parse(readFileSync("package.json", "utf8")).scripts;
  expect(scripts["build:demo"]).toContain("VITE_API=mock");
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
