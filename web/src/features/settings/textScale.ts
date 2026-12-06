import { useState } from "react";
import { parseTextScale, rootFontSize, type TextScale } from "../../model/textSize";

// The text size is kept in this browser only: the runtime has no route for
// app settings yet. Storage can be missing or blocked, so every access is
// guarded and the default applies.
const KEY = "redpact.textScale";

export function storedTextScale(): TextScale {
  try {
    return parseTextScale(window.localStorage.getItem(KEY));
  } catch {
    return parseTextScale(null);
  }
}

// applyTextScale sets the root font size, and the scale for parts drawn in
// pixels (the commit graph) to zoom by.
export function applyTextScale(scale: TextScale) {
  const root = document.documentElement;
  root.style.fontSize = rootFontSize(scale);
  root.style.setProperty("--rp-text-scale", String(scale));
}

export function useTextScale(): [TextScale, (s: TextScale) => void] {
  const [scale, setScale] = useState(storedTextScale);
  const set = (s: TextScale) => {
    setScale(s);
    applyTextScale(s);
    try {
      window.localStorage.setItem(KEY, String(s));
    } catch {
      // Not kept across reloads; the size still applies now.
    }
  };
  return [scale, set];
}
