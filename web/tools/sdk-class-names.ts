// Class names for CSS modules, the Apps SDK UI's included. The SDK styles
// its components with CSS modules; readable, stable names let the app's
// stylesheet adjust them (`.Alert-Description`, `.EmptyMessage-IconBadge`).
// A module's own class keeps its name and every other class gets the
// module's name in front, so two modules never share a class.
export function sdkClassName(name: string, filename: string): string {
  const file = filename.split("?")[0].replaceAll("\\", "/");
  const module = /([^/]+)\.module\.css$/.exec(file)?.[1] ?? "module";
  return name === module ? name : `${module}-${name}`;
}
