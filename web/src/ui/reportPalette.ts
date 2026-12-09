import { FALLBACK_PALETTE, type ReportPalette, type ThemeColours } from "../model/reportDocument";

// The app token behind each colour a report page gets. They are the SDK's
// semantic tokens, which follow data-theme, rather than the app's own names
// on :root, which already hold the root's theme.
const TOKENS: Record<keyof ThemeColours, string> = {
  bg: "var(--color-surface)",
  fg: "var(--color-text)",
  muted: "var(--color-text-secondary)",
  line: "var(--color-border)",
  soft: "var(--color-surface-tertiary)",
  accent: "var(--link-primary-text-color)",
  add: "var(--color-text-success)",
  addBg: "var(--color-background-success-soft-alpha)",
  // The same lighter steps the app uses on dark surfaces (kit.css).
  del: "light-dark(var(--color-text-danger), var(--red-300))",
  delBg: "var(--color-background-danger-soft-alpha)",
  warn: "light-dark(var(--color-text-warning), var(--orange-300))",
  warnBg: "var(--color-background-warning-soft-alpha)",
};

type Reader = (theme: "light" | "dark", css: string) => string;

// A colour the browser resolved; anything else (an empty or unresolved value,
// as in tests) is no colour.
const resolved = (v: string) => /^(rgb|#|color\(|hsl|oklch|oklab|lab|lch)/.test(v.trim());

// appPalette reads the app's colours in both themes and its fonts, for the
// report page: a page that paints var(--rp-bg) then sits on the app's own
// surface. A colour it cannot read keeps its fallback.
export function appPalette(read: Reader = probe): ReportPalette {
  const theme = (t: "light" | "dark"): ThemeColours => {
    const out = { ...FALLBACK_PALETTE[t] };
    for (const key of Object.keys(TOKENS) as (keyof ThemeColours)[]) {
      const v = read(t, TOKENS[key]);
      if (resolved(v)) {
        out[key] = v.trim();
      }
    }
    return out;
  };
  const font = (name: string, fallback: string) => {
    const v = typeof document === "undefined" ? "" : getComputedStyle(document.documentElement).getPropertyValue(name).trim();
    return v ? `${v}, ${fallback}` : fallback;
  };
  return {
    light: theme("light"),
    dark: theme("dark"),
    // The app's faces first; the page cannot load the app's font files, so
    // the system stack follows for a machine without them.
    sans: font("--font-sans", FALLBACK_PALETTE.sans),
    mono: font("--font-mono", FALLBACK_PALETTE.mono),
  };
}

// probe resolves a colour in one theme with a hidden element under its own
// data-theme, so the other theme can be read without switching the app.
function probe(theme: "light" | "dark", css: string): string {
  if (typeof document === "undefined" || !document.body) {
    return "";
  }
  const scope = document.createElement("div");
  scope.dataset.theme = theme;
  scope.style.cssText = `position:absolute;visibility:hidden;pointer-events:none;color-scheme:${theme}`;
  const el = document.createElement("span");
  el.style.color = css;
  scope.append(el);
  document.body.append(scope);
  const v = getComputedStyle(el).color;
  scope.remove();
  return el.style.color === "" ? "" : v;
}
