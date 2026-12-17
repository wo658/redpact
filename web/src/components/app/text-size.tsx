import { useState } from "react";

// Sizes scale the root font, which every rem in the page follows.
const sizes = [
  { name: "Small", px: "14px" },
  { name: "Default", px: "" },
  { name: "Large", px: "17px" },
] as const;
const key = "redpact.textSize";

export function savedTextSize() {
  try {
    return localStorage.getItem(key) ?? "";
  } catch {
    // Browser storage can be unavailable in private sessions.
    return "";
  }
}

export function applyTextSize(px: string) {
  document.documentElement.style.fontSize = px;
}

export function TextSize() {
  const [current, setCurrent] = useState(() => document.documentElement.style.fontSize || savedTextSize());
  function pick(px: string) {
    applyTextSize(px);
    setCurrent(px);
    try {
      if (px) {
        localStorage.setItem(key, px);
      } else {
        localStorage.removeItem(key);
      }
    } catch {
      // Keep the size for this session even when storage is disabled.
    }
  }
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 py-4">
      <span id="text-size" className="text-sm font-medium">
        Text size
      </span>
      <div role="radiogroup" aria-labelledby="text-size" className="flex rounded-lg bg-muted p-0.5">
        {sizes.map((size) => (
          <button
            key={size.name}
            type="button"
            role="radio"
            aria-checked={current === size.px}
            onClick={() => pick(size.px)}
            className="rounded-md px-2.5 py-1 text-xs text-muted-foreground aria-checked:bg-background aria-checked:text-foreground aria-checked:shadow-xs"
          >
            {size.name}
          </button>
        ))}
      </div>
    </div>
  );
}
