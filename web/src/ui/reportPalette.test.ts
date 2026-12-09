import { describe, expect, it } from "vitest";
import { FALLBACK_PALETTE } from "../model/reportDocument";
import { appPalette } from "./reportPalette";

describe("appPalette", () => {
  it("reads each report colour from the app's own token, in each theme", () => {
    const seen: string[] = [];
    const palette = appPalette((theme, css) => {
      seen.push(`${theme} ${css}`);
      return theme === "dark" ? "rgb(24, 24, 24)" : "rgb(255, 255, 255)";
    });
    expect(palette.light.bg).toBe("rgb(255, 255, 255)");
    expect(palette.dark.bg).toBe("rgb(24, 24, 24)");
    expect(seen).toContain("light var(--color-surface)");
    expect(seen).toContain("dark var(--color-text)");
    expect(seen).toContain("dark var(--color-border)");
  });

  it("keeps the fallback colours when the app's cannot be read", () => {
    expect(appPalette(() => "").light).toEqual(FALLBACK_PALETTE.light);
    expect(appPalette(() => "var(--color-surface)").dark).toEqual(FALLBACK_PALETTE.dark);
  });
});
