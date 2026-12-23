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
  // A Redpact app running for the first worktree, so its page shows the address.
  "projects/0/stack": {
    projectId: "0",
    services: [
      {
        name: "waitlist-api",
        kind: "app",
        repo: "waitlist-api",
        repoId: "0",
        state: "ready",
        uses: ["mysql", "redis", "kafka"],
        instances: [{ state: "running", checkoutId: "vacancy", host: "127.0.0.1", ports: { 0: 4312 } }],
        variants: [],
      },
      {
        name: "mysql",
        kind: "inline",
        provider: "container",
        image: "mysql:8.4",
        state: "ready",
        uses: [],
        instances: [{ state: "running" }],
        variants: [],
      },
      {
        name: "redis",
        kind: "inline",
        provider: "container",
        image: "redis:7",
        state: "ready",
        uses: [],
        instances: [{ state: "running" }],
        variants: [],
      },
      {
        name: "kafka",
        kind: "inline",
        provider: "container",
        image: "apache/kafka:4.1.0",
        state: "ready",
        uses: [],
        instances: [{ state: "running" }],
        variants: [],
      },
    ],
  },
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
