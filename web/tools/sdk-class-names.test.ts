import { describe, expect, it } from "vitest";
import { sdkClassName } from "./sdk-class-names";

describe("sdkClassName", () => {
  const sdk = "/w/node_modules/@openai/apps-sdk-ui/dist/es/components";
  it.each([
    ["the component's own class keeps its name", "Button", `${sdk}/Button/Button.module.css`, "Button"],
    ["a part gets the component's prefix", "MenuList", `${sdk}/Menu/Menu.module.css`, "Menu-MenuList"],
    ["a part with a generic name", "Container", `${sdk}/Textarea/Textarea.module.css`, "Textarea-Container"],
    ["a query on the file name", "IconBadge", `${sdk}/EmptyMessage/EmptyMessage.module.css?used`, "EmptyMessage-IconBadge"],
    ["Windows paths", "Title", "C:\\w\\node_modules\\@openai\\apps-sdk-ui\\dist\\es\\components\\Alert\\Alert.module.css", "Alert-Title"],
    ["the app's own modules are prefixed by file", "row", "/w/src/ui/Tree.module.css", "Tree-row"],
  ])("%s", (_, name, file, want) => {
    expect(sdkClassName(name, file)).toBe(want);
  });
});
