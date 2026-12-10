import { Button } from "@openai/apps-sdk-ui/components/Button";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { Fragment } from "react";

// FilePath is a file's path as Xcode's jump bar draws it: the folders in
// grey and the file in the text colour, parted by small chevrons.
export function FilePath({ path }: { path: string }) {
  const parts = path.split("/");
  return (
    <nav className="file-path" aria-label="Path" title={path}>
      {parts.map((part, i) => (
        <Fragment key={i}>
          {i > 0 && <ChevronRight className="file-path-sep" aria-hidden="true" />}
          <span className={i === parts.length - 1 ? "file-path-name ell" : "ell"}>{part}</span>
        </Fragment>
      ))}
    </nav>
  );
}

// FileBar is the one bar over an open file, in a diff and in a file tree
// alike, as Xcode's jump bar is the same over its editor and its code
// review: the path, and nothing else to read (no icon, copy button or line
// count). A diff adds at the right end how many changes the file has and
// the buttons that step through them, as Xcode's "2 changes ‹ ›".
export function FileBar({
  path,
  changes,
  onPrevious,
  onNext,
}: {
  path: string;
  changes?: number;
  onPrevious?: () => void;
  onNext?: () => void;
}) {
  return (
    <div className="file-bar">
      <FilePath path={path} />
      {changes !== undefined && (
        <span className="file-bar-changes t-meta t-num">
          <span>{changes === 1 ? "1 change" : `${changes} changes`}</span>
          <Button
            color="secondary"
            variant="ghost"
            size="xs"
            uniform
            aria-label="Previous change"
            disabled={changes === 0}
            onClick={onPrevious}
          >
            <ChevronLeft className="icon icon-sm" aria-hidden="true" />
          </Button>
          <Button color="secondary" variant="ghost" size="xs" uniform aria-label="Next change" disabled={changes === 0} onClick={onNext}>
            <ChevronRight className="icon icon-sm" aria-hidden="true" />
          </Button>
        </span>
      )}
    </div>
  );
}
