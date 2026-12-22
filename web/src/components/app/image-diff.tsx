import { useState, type PointerEvent, type SyntheticEvent } from "react";
import type { FileChange, Image } from "@/api/generated/git";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";

const modes = ["Side by side", "Swipe", "Onion skin"] as const;
type Mode = (typeof modes)[number];
type Side = "Old" | "New";
// Width and height once the image loaded, or "failed".
type Loaded = Partial<Record<Side, string>>;

function fileSize(bytes: number) {
  if (bytes < 1000) {
    return bytes + " B";
  }
  const [value, unit] = bytes < 999_500 ? [bytes / 1000, " KB"] : [bytes / 1_000_000, " MB"];
  return (value < 10 ? Number(value.toFixed(1)) : Math.round(value)) + unit;
}

const inks: Record<Side, string> = { Old: "text-destructive", New: "text-success" };
const frame = "image-backdrop max-w-full overflow-hidden rounded-md border shadow-xs";
const fit = "block max-h-[60vh] max-w-full";

export function ImageDiff({ file, source }: { file: FileChange; source: (blob: string) => string }) {
  const [mode, setMode] = useState<Mode>("Side by side");
  const [position, setPosition] = useState(50);
  const [loaded, setLoaded] = useState<Loaded>({});
  const name = file.path.slice(file.path.lastIndexOf("/") + 1);
  const { oldImage, newImage } = file;
  const comparable = !!oldImage && !!newImage && loaded.Old !== "failed" && loaded.New !== "failed";
  const shown = comparable ? mode : "Side by side";

  function picture(side: Side, image: Image) {
    return {
      src: source(image.blob),
      alt: side + " " + name,
      draggable: false,
      onLoad: ({ currentTarget: { naturalWidth, naturalHeight } }: SyntheticEvent<HTMLImageElement>) =>
        setLoaded((prev) => ({ ...prev, [side]: naturalWidth + " × " + naturalHeight + " px · " })),
      onError: () => setLoaded((prev) => ({ ...prev, [side]: "failed" })),
    };
  }
  function details(side: Side, image: Image) {
    return (loaded[side] ?? "") + fileSize(image.size);
  }
  function drag(event: PointerEvent<HTMLDivElement>) {
    const box = event.currentTarget.getBoundingClientRect();
    if (shown === "Swipe" && event.buttons === 1 && box.width) {
      event.currentTarget.setPointerCapture(event.pointerId);
      setPosition(Math.round(Math.max(0, Math.min(1, (event.clientX - box.left) / box.width)) * 100));
    }
  }

  function column(label: Side, image?: Image) {
    // An added or deleted file has nothing on its other side.
    if (!image && file.status !== "modified") {
      return null;
    }
    return (
      <figure className="flex min-w-0 flex-col items-center gap-2">
        <span className={"font-medium " + inks[label]}>{label}</span>
        {!image ? (
          <p className="py-6 text-muted-foreground">Preview unavailable</p>
        ) : loaded[label] === "failed" ? (
          <p className="py-6 text-muted-foreground">Couldn’t load image</p>
        ) : (
          <div className={frame}>
            <img {...picture(label, image)} className={fit} />
          </div>
        )}
        {image && <figcaption className="text-muted-foreground tabular-nums">{details(label, image)}</figcaption>}
      </figure>
    );
  }

  return (
    <div className="flex flex-col items-center gap-4 border-t p-4 text-xs">
      {shown === "Side by side" || !oldImage || !newImage ? (
        <div className={"grid w-full items-start gap-4 " + (file.status === "modified" ? "@min-[480px]:grid-cols-2" : "")}>
          {column("Old", oldImage)}
          {column("New", newImage)}
        </div>
      ) : (
        <>
          <div className="flex w-full flex-wrap justify-between gap-x-4 gap-y-1 text-muted-foreground tabular-nums">
            <span>
              <span className={"font-medium " + inks.Old}>Old</span> {details("Old", oldImage)}
            </span>
            <span>
              <span className={"font-medium " + inks.New}>New</span> {details("New", newImage)}
            </span>
          </div>
          <div className={frame}>
            <div
              className={"relative isolate select-none " + (shown === "Swipe" ? "cursor-ew-resize touch-pan-y" : "")}
              onPointerDown={drag}
              onPointerMove={drag}
            >
              {/* The new image sets the box; the old one is fitted into it, so versions of different resolution line up. */}
              <img
                {...picture("New", newImage)}
                className={fit}
                style={shown === "Swipe" ? { clipPath: `inset(0 0 0 ${position}%)` } : { opacity: position / 100 }}
              />
              {/* plus-lighter adds the two fades up to a full image, where plain opacity would let the backdrop through. */}
              <img
                {...picture("Old", oldImage)}
                className={"absolute inset-0 size-full object-contain " + (shown === "Swipe" ? "" : "mix-blend-plus-lighter")}
                style={shown === "Swipe" ? { clipPath: `inset(0 ${100 - position}% 0 0)` } : { opacity: 1 - position / 100 }}
              />
              {shown === "Swipe" && (
                <span
                  aria-hidden="true"
                  className="pointer-events-none absolute inset-y-0 w-0.5 -translate-x-1/2 bg-primary"
                  style={{ left: position + "%" }}
                />
              )}
            </div>
          </div>
          <input
            type="range"
            aria-label={shown === "Swipe" ? "Swipe position" : "New image opacity"}
            className="w-full max-w-sm accent-primary"
            value={position}
            onChange={(event) => setPosition(Number(event.target.value))}
          />
        </>
      )}
      {comparable && (
        <Tabs value={mode} onValueChange={(value) => setMode(value as Mode)}>
          <TabsList aria-label="Image comparison">
            {modes.map((item) => (
              <TabsTrigger key={item} value={item}>
                {item}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
      )}
    </div>
  );
}
