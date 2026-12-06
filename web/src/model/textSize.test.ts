import { describe, expect, it } from "vitest";
import { DEFAULT_TEXT_SCALE, TEXT_SCALES, parseTextScale, rootFontSize } from "./textSize";

describe("parseTextScale", () => {
  it.each([
    { raw: "1.125", want: 1.125 },
    { raw: "1", want: 1 },
    { raw: null, want: DEFAULT_TEXT_SCALE },
    { raw: "", want: DEFAULT_TEXT_SCALE },
    { raw: "big", want: DEFAULT_TEXT_SCALE },
    // Only the offered steps: a stored value from elsewhere is ignored.
    { raw: "3", want: DEFAULT_TEXT_SCALE },
  ])("reads $raw as $want", ({ raw, want }) => {
    expect(parseTextScale(raw)).toBe(want);
  });

  // The design system's sizes are drawn at 16px.
  it("defaults to the browser's 16px", () => {
    expect(TEXT_SCALES).toContain(DEFAULT_TEXT_SCALE);
    expect(rootFontSize(DEFAULT_TEXT_SCALE)).toBe("16px");
    expect(rootFontSize(1)).toBe("16px");
  });
});
