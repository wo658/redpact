import manifest from "virtual:material-icons";

// Material Icon Theme lookups: exact file names first, then the longest
// extension (d.ts before ts), then the generic icon. `light` picks the
// variant the theme ships for light backgrounds, where it has one.

function lookup(map: Record<string, string> | undefined, key: string) {
  return map && Object.hasOwn(map, key) ? map[key] : undefined;
}

function baseName(path: string) {
  return path.replaceAll("\\", "/").toLowerCase().split("/").filter(Boolean).at(-1) ?? "";
}

function fileId(path: string, light: boolean) {
  const name = baseName(path);
  const variant = light ? manifest.light : undefined;
  const named = lookup(variant?.fileNames, name) ?? lookup(manifest.fileNames, name);
  if (named) {
    return named;
  }
  for (let dot = name.indexOf("."); dot !== -1; dot = name.indexOf(".", dot + 1)) {
    const extension = name.slice(dot + 1);
    const id = lookup(variant?.fileExtensions, extension) ?? lookup(manifest.fileExtensions, extension);
    if (id) {
      return id;
    }
  }
  return variant?.file ?? manifest.file;
}

function folderId(path: string, expanded: boolean, light: boolean) {
  const name = baseName(path);
  const variant = light ? manifest.light : undefined;
  if (expanded) {
    return (
      lookup(variant?.folderNamesExpanded, name) ??
      lookup(manifest.folderNamesExpanded, name) ??
      variant?.folderExpanded ??
      manifest.folderExpanded
    );
  }
  return lookup(variant?.folderNames, name) ?? lookup(manifest.folderNames, name) ?? variant?.folder ?? manifest.folder;
}

function iconUrl(id: string | undefined) {
  const definition = id ? manifest.iconDefinitions?.[id] : undefined;
  return `${import.meta.env.BASE_URL}${definition?.iconPath ?? "material-icons/file.svg"}`;
}

export function fileIconUrl(path: string, light = false): string {
  return iconUrl(fileId(path, light));
}

export function folderIconUrl(path: string, expanded: boolean, light = false): string {
  return iconUrl(folderId(path, expanded, light));
}
