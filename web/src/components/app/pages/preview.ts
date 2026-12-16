import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen } from "storybook/test";
import { App } from "../app";
import { sampleRead, sampleWrite } from "../sample-data";

export const page = {
  component: App,
  parameters: { layout: "fullscreen", controls: { disable: true } },
  tags: ["!manifest"],
} satisfies Meta<typeof App>;
export type Story = StoryObj<typeof page>;
export type Context = Parameters<NonNullable<Story["play"]>>[0];
const bases: Record<string, unknown> = {
  "repos/0/base": { repoId: "0", base: "main", chosen: false, branches: ["develop", "main", "origin/main"] },
  "repos/1/base": { repoId: "1", base: "main", chosen: false, branches: ["main"] },
};
export const demo: Story = {
  args: {
    read: async (path, signal) => (path in bases ? bases[path] : sampleRead(path, signal)),
    write: async (path, body?: { branch?: string }) => {
      if (path.endsWith("/base")) {
        return { repoId: "0", base: body?.branch ?? "main", chosen: !!body, branches: ["develop", "main", "origin/main"] };
      }
      return sampleWrite(path, body);
    },
  },
};
async function openSidebar({ canvas, userEvent }: Context) {
  await canvas.findByRole("tab", { name: "Overview" });
  if (!canvas.queryByRole("button", { name: "Settings" })) {
    await userEvent.click(canvas.getByRole("button", { name: "Toggle sidebar" }));
  }
}

export async function navigate(ctx: Context, name: string) {
  await openSidebar(ctx);
  await ctx.userEvent.click(await screen.findByRole("button", { name }));
}
