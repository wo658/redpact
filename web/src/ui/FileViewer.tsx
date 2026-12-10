import { uiCopy } from "./copy";
import { CodeSource } from "./code";
import { FileBar } from "./FileBar";
import { StateMessage } from "./StateMessage";

// FileViewer shows one whole file under the same bar a diff has, its path
// and nothing else, then the lines, highlighted, numbered and wrapped. Null
// lines mean the file is not at that commit. `added` marks lines a change
// added.
export function FileViewer({ path, lines, added }: { path: string; lines: string[] | null; added?: Set<number> }) {
  return (
    <section className="viewer" aria-label={`File ${path}`}>
      <FileBar path={path} />
      {lines ? (
        <CodeSource path={path} lines={lines} added={added} />
      ) : (
        <StateMessage title={uiCopy.fileViewer.thisFileIsNotInThisCommit} />
      )}
    </section>
  );
}
