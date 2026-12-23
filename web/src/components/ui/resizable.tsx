import * as React from "react";
import { cn } from "cn";

const prefix = "redpact.size.";

function savedSize(name: string) {
  try {
    const size = Number(localStorage.getItem(prefix + name));
    return size > 0 ? size : null;
  } catch {
    // Browser storage can be unavailable in private sessions.
    return null;
  }
}

// usePaneSize keeps the size a person chose for a pane in this browser. It is
// null until they choose one, so the pane's own CSS decides its default.
export function usePaneSize(name: string) {
  const [size, setSize] = React.useState(() => savedSize(name));
  const resize = React.useCallback(
    (next: number | null) => {
      setSize(next);
      try {
        if (next === null) {
          localStorage.removeItem(prefix + name);
        } else {
          localStorage.setItem(prefix + name, String(next));
        }
      } catch {
        // Keep the size for this session even when storage is disabled.
      }
    },
    [name],
  );
  return [size, resize] as const;
}

type Edge = "left" | "right" | "bottom";
type HandleProps = {
  label: string;
  // The side of the pane the handle moves.
  edge: Edge;
  min: number;
  max: number;
};

const growKeys = { left: "ArrowLeft", right: "ArrowRight", bottom: "ArrowDown" };
const shrinkKeys = { left: "ArrowRight", right: "ArrowLeft", bottom: "ArrowUp" };

export function ResizeHandle({
  label,
  edge,
  min,
  max,
  pane,
  onResize,
  className,
}: HandleProps & {
  pane: React.RefObject<HTMLElement | null>;
  onResize: (size: number | null) => void;
  className?: string;
}) {
  const [shown, setShown] = React.useState(min);
  const drag = React.useRef({ from: 0, size: 0 });
  const bound = (value: number) => Math.round(Math.max(min, Math.min(max, value)));
  // The pane's CSS may hold it below the chosen size in a narrow window, so
  // every change starts from the size it is drawn at.
  function measure() {
    const box = pane.current?.getBoundingClientRect();
    return (edge === "bottom" ? box?.height : box?.width) ?? 0;
  }
  React.useEffect(() => {
    const node = pane.current;
    if (!node) {
      return;
    }
    const observer = new ResizeObserver(() => {
      setShown(edge === "bottom" ? node.getBoundingClientRect().height : node.getBoundingClientRect().width);
    });
    observer.observe(node);
    return () => observer.disconnect();
  }, [pane, edge]);
  const at = (e: React.PointerEvent) => (edge === "bottom" ? e.clientY : e.clientX);
  return (
    <div
      role="separator"
      tabIndex={0}
      title="Drag to resize, double-click to reset"
      aria-label={label}
      aria-orientation={edge === "bottom" ? "horizontal" : "vertical"}
      aria-valuemin={min}
      aria-valuemax={max}
      aria-valuenow={bound(shown)}
      className={cn(
        "relative z-10 shrink-0 touch-none select-none outline-none after:absolute after:bg-transparent after:transition-colors hover:after:bg-primary/40 focus-visible:after:bg-primary active:after:bg-primary/60",
        edge === "bottom"
          ? "h-2 cursor-row-resize after:inset-x-0 after:top-0.5 after:h-0.5"
          : "w-2 cursor-col-resize after:inset-y-0 after:w-0.5",
        // Lie over the neighbour's padding, clear of the pane's own scrollbar.
        edge === "right" && "-mr-2 after:left-0",
        edge === "left" && "after:left-[3px]",
        className,
      )}
      onPointerDown={(e) => {
        if (e.button !== 0) {
          return;
        }
        drag.current = { from: at(e), size: measure() };
        e.currentTarget.setPointerCapture(e.pointerId);
      }}
      onPointerMove={(e) => {
        if (!e.currentTarget.hasPointerCapture(e.pointerId) || at(e) === drag.current.from) {
          return;
        }
        const moved = at(e) - drag.current.from;
        onResize(bound(drag.current.size + (edge === "left" ? -moved : moved)));
      }}
      onDoubleClick={() => onResize(null)}
      onKeyDown={(e) => {
        const next = {
          [growKeys[edge]]: measure() + 16,
          [shrinkKeys[edge]]: measure() - 16,
          Home: min,
          End: max,
        }[e.key];
        if (next === undefined) {
          return;
        }
        e.preventDefault();
        onResize(bound(next));
      }}
    />
  );
}

// ResizablePane is a pane and the handle on its edge. The chosen size reaches
// its className as --pane-size, unset until a person picks one. It holds the
// size itself, so dragging does not draw its children again.
export function ResizablePane({
  as = "div",
  name,
  label,
  edge,
  min,
  max,
  handleClassName,
  ...props
}: Omit<React.ComponentProps<"div">, "ref" | "style"> &
  HandleProps & {
    as?: "div" | "nav" | "aside" | "pre";
    // Names the size in this browser's storage.
    name: string;
    handleClassName?: string;
  }) {
  const Pane = as as "div";
  const pane = React.useRef<HTMLDivElement>(null);
  const [size, resize] = usePaneSize(name);
  const handle = <ResizeHandle label={label} edge={edge} min={min} max={max} pane={pane} onResize={resize} className={handleClassName} />;
  return (
    <>
      {edge === "left" && handle}
      <Pane ref={pane} style={size === null ? undefined : ({ "--pane-size": size + "px" } as React.CSSProperties)} {...props} />
      {edge !== "left" && handle}
    </>
  );
}
