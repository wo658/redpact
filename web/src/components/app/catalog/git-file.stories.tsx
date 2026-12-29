import type { Meta, StoryObj } from "@storybook/react-vite";
import { FileViewer } from "../git-graph";
import { graph, read } from "../git-data";

const meta = {
  title: "Redpact/Git Graph/FileViewer",
  component: FileViewer,
  tags: ["autodocs"],
  args: { path: "repos/demo/commits/" + graph.commits[0].sha, read },
} satisfies Meta<typeof FileViewer>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Source: Story = {};
export const Markdown: Story = {
  args: {
    read: async (path) =>
      path.endsWith("/tree")
        ? { paths: ["README.md", "build.gradle.kts", "docs/alerts.md"] }
        : {
            lines: [
              "---",
              "owner: waitlist",
              "---",
              "",
              "# Waitlist",
              "",
              "Tells families when a **daycare seat** opens. See the [Kotlin docs](https://kotlinlang.org/docs/home.html).",
              "",
              "## Run it",
              "",
              "```kotlin",
              "fun main() = runApplication<Waitlist>()",
              "```",
              "",
              "1. Start `redis`",
              "2. Apply the migrations",
              "   - `V1__create_waitlist.sql`",
              "",
              "- [x] Send seat notices as one batch",
              "- [ ] Forecast the wait",
              "",
              "| Service | Port |",
              "| --- | --- |",
              "| MySQL | 3306 |",
              "| Redis | 6379 |",
              "",
              "> Seat counts expire after a minute.",
              "",
              "![Seat chart](docs/seats.png)",
            ],
          },
  },
};
export const Empty: Story = { args: { read: async () => ({ paths: [] }) } };
export const Unavailable: Story = {
  args: {
    read: async (path) => {
      if (path.endsWith("/tree")) {
        return { paths: ["logo.png"] };
      }
      throw new Error("Binary");
    },
  },
};
