import { describe, expect, it } from "vitest";
import { add, sub } from "./math";

describe("math", () => {
  it("adds two numbers", () => {
    expect(add(1, 2)).toBe(3);
  });

  it("subtracts", () => {
    expect(sub(3, 2)).toBe(1);
  });
});
