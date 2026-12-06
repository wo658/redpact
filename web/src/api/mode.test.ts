import { describe, expect, it } from "vitest";
import { usesRuntime } from "./mode";

describe("usesRuntime", () => {
  it.each([
    { env: { PROD: true }, want: true },
    { env: { PROD: true, VITE_API: "mock" }, want: false },
    { env: { PROD: false }, want: false },
    { env: { PROD: false, VITE_API: "http" }, want: true },
  ])("$env → $want", ({ env, want }) => {
    expect(usesRuntime(env)).toBe(want);
  });
});
