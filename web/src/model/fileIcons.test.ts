import { describe, expect, it } from "vitest";
import { fileIconUrl, folderIconUrl } from "./fileIcons";

describe("fileIconUrl", () => {
  it.each([
    ["src/payments/PaymentClient.kt", "kotlin.svg"],
    ["package.json", "nodejs.svg"],
    ["db/migration/V15__product_trigram.sql", "database.svg"],
    ["README.md", "readme.svg"],
    ["config/app.yml", "yaml.svg"],
    ["LICENSE-unknown.zzz", "file.svg"],
  ])("%s → %s", (path, icon) => {
    expect(fileIconUrl(path).endsWith(`material-icons/${icon}`)).toBe(true);
  });
});

describe("folderIconUrl", () => {
  it("names closed and open folders", () => {
    expect(folderIconUrl("src", false).endsWith("material-icons/folder-src.svg")).toBe(true);
    expect(folderIconUrl("src", true).endsWith("material-icons/folder-src-open.svg")).toBe(true);
    expect(folderIconUrl("zzz-nothing", false).endsWith("material-icons/folder.svg")).toBe(true);
  });
});
