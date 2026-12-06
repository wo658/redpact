import { uiCopy } from "./copy";
import { useEffect, useRef, useState, type CSSProperties } from "react";

// useWide is true when there is room for side-by-side panes.
export function useWide(minWidth = 768): boolean {
  const query = `(min-width: ${minWidth}px)`;
  const get = () => (typeof window !== "undefined" && window.matchMedia ? window.matchMedia(query).matches : false);
  const [wide, setWide] = useState(get);
  useEffect(() => {
    const m = window.matchMedia?.(query);
    const on = () => setWide(m?.matches ?? false);
    m?.addEventListener("change", on);
    return () => m?.removeEventListener("change", on);
  }, [query]);
  return wide;
}

export type SplitHandle = {
  value: number;
  min: number;
  max: number;
  onPointerDown: (e: React.PointerEvent) => void;
  onPointerMove: (e: React.PointerEvent) => void;
  onPointerUp: (e: React.PointerEvent) => void;
  onKeyDown: (e: React.KeyboardEvent) => void;
};

// useSplit keeps the height of the pane above a splitter, which dragging
// or the arrow keys change.
export function useSplit(initial: number, min: number, max: number): [number, SplitHandle] {
  const [size, setSize] = useState(initial);
  const drag = useRef<{ from: number; size: number } | null>(null);
  const clamp = (v: number) => Math.min(max, Math.max(min, v));
  return [
    size,
    {
      value: size,
      min,
      max,
      onPointerDown: (e) => {
        e.preventDefault(); // no text selection while dragging
        e.currentTarget.setPointerCapture?.(e.pointerId);
        drag.current = { from: e.clientY, size };
      },
      onPointerMove: (e) => {
        if (drag.current) {
          setSize(clamp(drag.current.size + e.clientY - drag.current.from));
        }
      },
      onPointerUp: () => {
        drag.current = null;
      },
      onKeyDown: (e) => {
        const step = { ArrowUp: -16, ArrowDown: 16 }[e.key];
        if (step) {
          e.preventDefault();
          setSize((s) => clamp(s + step));
        }
      },
    },
  ];
}

// Splitter is the grip between a list and the pane under it.
export function Splitter({ label, value, min, max, ...handlers }: SplitHandle & { label: string }) {
  return (
    <div
      className="splitter"
      role="separator"
      tabIndex={0}
      aria-orientation="horizontal"
      aria-valuenow={value}
      aria-valuemin={min}
      aria-valuemax={max}
      aria-label={label}
      {...handlers}
    />
  );
}

// Widths people set, by split name: kept while the app runs and, where the
// browser allows it, across reloads.
const widths = new Map<string, number>();
const storeKey = (name: string) => `redpact.split.${name}`;

function storedWidth(name: string): number | undefined {
  if (widths.has(name)) {
    return widths.get(name);
  }
  try {
    const v = Number(window.localStorage.getItem(storeKey(name)));
    return v > 0 ? v : undefined;
  } catch {
    return undefined;
  }
}

function storeWidth(name: string, w: number | undefined) {
  if (w === undefined) {
    widths.delete(name);
  } else {
    widths.set(name, w);
  }
  try {
    if (w === undefined) {
      window.localStorage.removeItem(storeKey(name));
    } else {
      window.localStorage.setItem(storeKey(name), String(w));
    }
  } catch {
    // Not kept across reloads; the width still holds while the app runs.
  }
}

function splitKeys(): string[] {
  try {
    const keys: string[] = [];
    for (let i = 0; i < window.localStorage.length; i++) {
      const k = window.localStorage.key(i);
      if (k?.startsWith("redpact.split.")) {
        keys.push(k);
      }
    }
    return keys;
  } catch {
    return [];
  }
}

// savedSplits counts the widths people set that the browser keeps.
export function savedSplits(): number {
  return splitKeys().length;
}

// resetSplits forgets every width people set; panes open at their default
// widths next time they are shown.
export function resetSplits(): void {
  widths.clear();
  for (const k of splitKeys()) {
    try {
      window.localStorage.removeItem(k);
    } catch {
      // Nothing to forget where the browser kept nothing.
    }
  }
}

export type SideSplit = {
  value: number;
  min: number;
  // Sets --side on the box that holds both panes once resized; until then
  // its CSS gives the side pane a default width.
  style: CSSProperties;
  onPointerDown: (e: React.PointerEvent) => void;
  onPointerMove: (e: React.PointerEvent) => void;
  onPointerUp: (e: React.PointerEvent) => void;
  onKeyDown: (e: React.KeyboardEvent) => void;
  onDoubleClick: () => void;
};

type SideOptions = {
  name: string;
  // The CSS default width, for when the pane cannot be measured.
  initial: number;
  min: number;
  // The width the main pane keeps however far the side pane grows.
  mainMin: number;
  // Which side of the main pane the resized pane is on.
  side: "left" | "right";
};

// The file tree of a commit in History keeps one width across its tabs.
export const historyFiles: SideOptions = { name: "history-files", initial: 280, min: 160, mainMin: 360, side: "left" };

// useSideSplit keeps the width of a pane beside the main pane, which
// dragging the splitter between them or the arrow keys change; a double
// click restores the default.
export function useSideSplit({ name, initial, min, mainMin, side }: SideOptions): SideSplit {
  // Null until resized: the side pane keeps its CSS default width.
  const [size, setSize] = useState<number | null>(() => storedWidth(name) ?? null);
  const drag = useRef<{ from: number; size: number } | null>(null);
  const sign = side === "left" ? 1 : -1;
  const current = (bar: Element) => {
    if (size !== null) {
      return size;
    }
    const pane = side === "left" ? bar.previousElementSibling : bar.nextElementSibling;
    return pane?.getBoundingClientRect().width || initial;
  };
  const clamp = (v: number, box: Element | null) => {
    // Leave the main pane room; an unmeasured box (no layout) sets no cap.
    const room = box?.getBoundingClientRect().width ?? 0;
    const max = room > 0 ? Math.max(min, room - mainMin) : Infinity;
    return Math.round(Math.min(max, Math.max(min, v)));
  };
  const set = (w: number | null) => {
    setSize(w);
    storeWidth(name, w ?? undefined);
  };
  return {
    value: size ?? initial,
    min,
    style: size === null ? {} : ({ "--side": `${size}px` } as CSSProperties),
    onPointerDown: (e) => {
      e.preventDefault(); // no text selection while dragging
      e.currentTarget.setPointerCapture?.(e.pointerId);
      drag.current = { from: e.clientX, size: current(e.currentTarget) };
    },
    onPointerMove: (e) => {
      if (drag.current) {
        set(clamp(drag.current.size + sign * (e.clientX - drag.current.from), e.currentTarget.parentElement));
      }
    },
    onPointerUp: () => {
      drag.current = null;
    },
    onKeyDown: (e) => {
      const step = { ArrowLeft: -16, ArrowRight: 16 }[e.key];
      if (step) {
        e.preventDefault();
        set(clamp(current(e.currentTarget) + sign * step, e.currentTarget.parentElement));
      }
    },
    onDoubleClick: () => set(null),
  };
}

// SideSplitter is the grip between a side pane and the main pane: no more
// than the rule already there until it is hovered, focused or dragged.
export function SideSplitter({ label, value, min, style: _style, ...handlers }: SideSplit & { label: string }) {
  return (
    <div
      className="side-splitter"
      role="separator"
      tabIndex={0}
      aria-orientation="vertical"
      aria-valuenow={value}
      aria-valuemin={min}
      aria-label={label}
      title={uiCopy.split.dragToResizeDoubleClickToReset}
      {...handlers}
    />
  );
}
