// Text size is one scale on the root font size. Text and spacing are in rem,
// so the whole app grows or shrinks together.

export const TEXT_SCALES = [0.9375, 1, 1.0625, 1.125, 1.1875] as const;
export type TextScale = (typeof TEXT_SCALES)[number];

// The browser's 16px, which the design system's sizes are drawn at.
export const DEFAULT_TEXT_SCALE: TextScale = 1;

// parseTextScale reads a stored value, keeping only the offered steps.
export function parseTextScale(raw: string | null): TextScale {
  const n = Number(raw);
  return (TEXT_SCALES as readonly number[]).includes(n) && raw !== "" && raw !== null ? (n as TextScale) : DEFAULT_TEXT_SCALE;
}

export function rootFontSize(scale: number): string {
  return `${16 * scale}px`;
}

export function scaleLabel(scale: number): string {
  return `${Math.round(scale * 100)}%`;
}
