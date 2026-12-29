import { expect, it } from "vitest";

it("registers every shared UI component in Storybook with examples and documentation", async () => {
  const components = import.meta.glob(["./components/ui/*.tsx", "!./components/ui/*.stories.tsx", "!./components/ui/*.test.tsx"]);
  const stories = import.meta.glob<{ default: { title: string; component: unknown; tags: string[] } }>("./components/ui/*.stories.tsx");
  for (const path of Object.keys(components)) {
    const story = path.replace(".tsx", ".stories.tsx");
    expect(stories[story], path).toBeDefined();
    const module = await stories[story]();
    expect(module.default.title).toMatch(/^UI\//);
    expect(module.default.component).toBeDefined();
    expect(module.default.tags).toContain("autodocs");
    expect(Object.keys(module).some((name) => name !== "default")).toBe(true);
  }
});
