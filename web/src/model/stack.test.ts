import { describe, expect, it } from "vitest";
import type { StackInstance, StackService } from "../api/types";
import { engineDown, infraStatus, serviceParts, stackHealth } from "./stack";

const svc = (name: string, state: StackService["state"], more: Partial<StackService> = {}): StackService => ({
  name,
  kind: "inline",
  provider: "container",
  image: `${name}:1`,
  state,
  detail: "",
  variants: [],
  uses: [],
  instances: [],
  ...more,
});

const inst = (state: StackInstance["state"]): StackInstance => ({
  service: "app",
  checkoutId: "co-1",
  worktree: "/w",
  state,
  startedAt: "2026-12-02T00:00:00Z",
});

describe("stackHealth", () => {
  it.each([
    ["no services", [], { ready: 0, total: 0, attention: [] }],
    ["all ready", [svc("postgres", "ready"), svc("redis", "ready")], { ready: 2, total: 2, attention: [] }],
    ["one starting", [svc("postgres", "ready"), svc("app", "starting")], { ready: 1, total: 2, attention: ["app"] }],
    ["down before starting", [svc("app", "starting"), svc("redis", "down")], { ready: 0, total: 2, attention: ["redis", "app"] }],
  ])("%s", (_, services, want) => {
    expect(stackHealth(services)).toEqual(want);
  });
});

describe("infraStatus", () => {
  it.each([
    ["no services", [], null],
    ["all ready says nothing", [svc("postgres", "ready")], null],
    ["one starting", [svc("postgres", "ready"), svc("app", "starting")], { word: "starting", tone: "warn" }],
    ["one down", [svc("app", "starting"), svc("redis", "down")], { word: "1 down", tone: "fail" }],
    ["two down", [svc("app", "down"), svc("redis", "down")], { word: "2 down", tone: "fail" }],
  ])("%s", (_, services, want) => {
    expect(infraStatus(services)).toEqual(want);
  });
});

describe("serviceParts", () => {
  it.each([
    ["an inline container: its image", svc("postgres", "ready", { image: "postgres:16" }), [{ text: "postgres:16", mono: true }]],
    [
      "a Compose service: its file, and its name there when it differs",
      svc("db", "ready", {
        kind: "compose",
        provider: undefined,
        image: undefined,
        repo: "shop-api",
        path: "docker-compose.yml",
        composeService: "mysql",
      }),
      [{ text: "shop-api/docker-compose.yml", mono: true }, { text: "service mysql" }],
    ],
    [
      "an external service with variants",
      svc("llm", "ready", { kind: "external", provider: "external", image: undefined, variants: ["mock", "api"] }),
      [{ text: "external", mono: true }, { text: "Variants mock, api" }],
    ],
    [
      "an app pinned to a revision, what it uses, its running copies",
      svc("auth", "ready", {
        kind: "app",
        provider: undefined,
        image: undefined,
        repo: "auth-service",
        source: "pin:v1.4",
        uses: ["postgres", "kafka"],
        instances: [inst("running"), inst("starting"), inst("running")],
      }),
      [{ text: "App of auth-service" }, { text: "pin:v1.4", mono: true }, { text: "Uses postgres, kafka" }, { text: "2 running" }],
    ],
    [
      "an app on the base branch says nothing of its source",
      svc("api", "ready", { kind: "app", provider: undefined, image: undefined, repo: "shop-api", source: "base" }),
      [{ text: "App of shop-api" }],
    ],
    [
      "a starting service says why",
      svc("redis", "starting", { image: "redis:7", detail: "Starting for 1 worktree" }),
      [{ text: "redis:7", mono: true }, { text: "Starting for 1 worktree" }],
    ],
    [
      "a down service leaves the reason to the banner",
      svc("redis", "down", { image: "redis:7", detail: "Docker is not reachable" }),
      [{ text: "redis:7", mono: true }],
    ],
    ["an inline process", svc("mock", "ready", { provider: "process", image: undefined }), [{ text: "process", mono: true }]],
  ])("%s", (_, s, want) => {
    expect(serviceParts(s)).toEqual(want);
  });
});

describe("engineDown", () => {
  it.each([
    ["all up", [svc("postgres", "ready"), svc("app", "starting")], null],
    [
      "the first down service's reason",
      [svc("llm", "ready"), svc("redis", "down", { detail: "Docker is not reachable" })],
      "Docker is not reachable",
    ],
    ["a reason even without a detail", [svc("redis", "down")], "Docker is not reachable"],
  ])("%s", (_, services, want) => {
    expect(engineDown(services)).toBe(want);
  });
});
