import { hotkeysCoreFeature, selectionFeature, syncDataLoaderFeature } from "@headless-tree/core";
import { useTree } from "@headless-tree/react";
import { ChevronDown, ChevronRight } from "lucide-react";
import { useEffect, useMemo, type CSSProperties } from "react";
import { FileIcon, FolderIcon } from "./code";

export interface TreeEntry {
  path: string;
  // The change letter Git prints: added, modified, deleted.
  status?: "A" | "M" | "D";
  additions?: number;
  deletions?: number;
}

const statusTitle = { A: "Added", M: "Modified", D: "Deleted" } as const;

interface Node {
  id: string;
  name: string;
  kind: "file" | "folder";
  path?: string;
  children: string[];
  entry?: TreeEntry;
  // Changed files anywhere under a folder.
  changes: number;
}

function buildNodes(entries: TreeEntry[]) {
  const nodes = new Map<string, Node>([["root", { id: "root", name: "root", kind: "folder", children: [], changes: 0 }]]);
  const folders: string[] = [];
  for (const e of entries) {
    const parts = e.path.split("/");
    let parent = "root";
    parts.slice(0, -1).forEach((name, i) => {
      const id = `folder:${parts.slice(0, i + 1).join("/")}`;
      if (!nodes.has(id)) {
        nodes.set(id, { id, name, kind: "folder", children: [], changes: 0 });
        nodes.get(parent)!.children.push(id);
        folders.push(id);
      }
      if (e.status) {
        nodes.get(id)!.changes++;
      }
      parent = id;
    });
    const id = `file:${e.path}`;
    nodes.set(id, { id, name: parts[parts.length - 1], kind: "file", path: e.path, children: [], entry: e, changes: 0 });
    nodes.get(parent)!.children.push(id);
  }
  for (const n of nodes.values()) {
    n.children.sort((a, b) => {
      const x = nodes.get(a)!;
      const y = nodes.get(b)!;
      return x.kind !== y.kind ? (x.kind === "folder" ? -1 : 1) : x.name < y.name ? -1 : x.name > y.name ? 1 : 0;
    });
  }
  return { nodes, folders };
}

// FileTree is a keyboard-navigable folder tree of files with Material Icon
// Theme icons. A file ends in its +/- counts or change letter; a closed
// folder that holds changed files ends in their count. `expandAll` opens
// every folder (a list of changed files); otherwise only the folders on the
// way to the selected file start open (a whole repository).
export function FileTree({
  entries,
  selected,
  onSelect,
  label,
  expandAll = false,
  main = false,
}: {
  entries: TreeEntry[];
  selected: string | undefined;
  onSelect: (path: string) => void;
  label: string;
  expandAll?: boolean;
  // The page's main list: its picked row is blue until another list takes
  // focus, as macOS draws the list that has focus.
  main?: boolean;
}) {
  const { nodes, folders } = useMemo(() => buildNodes(entries), [entries]);
  const openOnPath = useMemo(() => {
    const parts = (selected ?? "").split("/").slice(0, -1);
    return parts.map((_, i) => `folder:${parts.slice(0, i + 1).join("/")}`);
  }, [selected]);
  const tree = useTree<Node>({
    rootItemId: "root",
    getItemName: (item) => item.getItemData().name,
    isItemFolder: (item) => item.getItemData().kind === "folder",
    dataLoader: {
      getItem: (id) => nodes.get(id) ?? nodes.get("root")!,
      getChildren: (id) => nodes.get(id)?.children ?? [],
    },
    initialState: { expandedItems: expandAll ? folders : openOnPath },
    state: { selectedItems: selected ? [`file:${selected}`] : [] },
    onPrimaryAction: (item) => {
      const path = item.getItemData().path;
      if (path) {
        onSelect(path);
      }
    },
    features: [syncDataLoaderFeature, selectionFeature, hotkeysCoreFeature],
  });

  // The tree keeps its own copy of the items; rebuild it when they change.
  useEffect(() => {
    tree.rebuildTree();
    // oxlint-disable-next-line react/exhaustive-effect-dependencies
  }, [nodes, tree]);

  return (
    <div {...tree.getContainerProps(label)} className="tree" data-list={main ? "main" : ""}>
      {tree.getItems().map((item) => {
        const n = item.getItemData();
        const folder = n.kind === "folder";
        const expanded = folder && item.isExpanded();
        const Chevron = expanded ? ChevronDown : ChevronRight;
        const e = n.entry;
        return (
          <button
            {...item.getProps()}
            key={item.getId()}
            type="button"
            className="tree-row"
            aria-selected={!folder && n.path === selected}
            title={n.path}
            style={{ "--depth": item.getItemMeta().level } as CSSProperties}
          >
            <span className="tree-twisty">{folder && <Chevron className="tree-twisty" aria-hidden="true" />}</span>
            {folder ? <FolderIcon path={n.name} expanded={expanded} /> : <FileIcon path={n.path ?? n.name} />}
            <span className="tree-name">{n.name}</span>
            {folder && !expanded && n.changes > 0 && (
              <abbr className="tree-changes" title={n.changes === 1 ? "1 changed file" : `${n.changes} changed files`}>
                {n.changes}
              </abbr>
            )}
            {e?.additions !== undefined && (
              <span className="tree-stat">
                <span className="add">+{e.additions}</span> <span className="del">−{e.deletions ?? 0}</span>
              </span>
            )}
            {e?.status && (
              <abbr className="tree-mark" title={statusTitle[e.status]}>
                {e.status}
              </abbr>
            )}
          </button>
        );
      })}
    </div>
  );
}
