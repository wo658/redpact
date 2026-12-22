import type { Meta, StoryObj } from "@storybook/react-vite";
import { FileDiff } from "./file-diff";

const path = "web/src/run-list.tsx";
const meta = {
  title: "Redpact/File diff",
  component: FileDiff,
  tags: ["autodocs"],
  args: { initial: true, file: { path, status: "modified", old: ["const run = runs[0]"], new: ["const run = selected ?? runs[0]"] } },
  render: (args) => <FileDiff key={args.file.path + args.initial} {...args} />,
  parameters: { controls: { include: ["initial", "file", "stat"] } },
} satisfies Meta<typeof FileDiff>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Modified: Story = { args: { stat: { path, insertions: 1, deletions: 1 } } };
export const Added: Story = {
  args: {
    file: { path: "web/src/run.ts", status: "added", old: null, new: ["export function currentRun(runs) {", "  return runs[0]", "}"] },
  },
};

// Pictures drawn here stand in for the runtime's; the story's blob is the picture itself.
function drawing(width: number, sun: string) {
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${width / 2}" viewBox="0 0 200 100"><path d="M0 70Q50 40 100 65T200 50V100H0Z" fill="#e8590c"/><circle cx="140" cy="32" r="16" fill="${sun}"/></svg>`;
  return { blob: "data:image/svg+xml," + encodeURIComponent(svg), size: width * 113 };
}
const image = { path: "assets/banner.png", old: null, new: null };
const imageSource = (blob: string) => blob;
export const ImageModified: Story = {
  args: {
    imageSource,
    file: { ...image, status: "modified", oldImage: drawing(480, "#fcc419"), newImage: drawing(960, "#4263eb") },
  },
};
export const ImageAdded: Story = { args: { imageSource, file: { ...image, status: "added", newImage: drawing(480, "#fcc419") } } };
export const Unavailable: Story = { args: { file: { path: "assets/preview.png", status: "modified", old: null, new: null } } };
