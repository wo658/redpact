import type { Meta, StoryObj } from "@storybook/react-vite";
import { ResizablePane } from "@/components/ui/resizable";

const meta = {
  title: "UI/Resizable",
  component: ResizablePane,
  tags: ["autodocs"],
  parameters: { layout: "padded" },
} satisfies Meta<typeof ResizablePane>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {
  args: { name: "story-side", label: "Side width", edge: "right", min: 120, max: 480 },
  render: (args) => (
    <div className="flex h-48 rounded-lg border text-sm">
      <ResizablePane {...args} className="w-[var(--pane-size,12rem)] border-r p-3">
        Files
      </ResizablePane>
      <div className="min-w-0 flex-1 p-3">Drag the line between the panes. Double-click it to reset.</div>
    </div>
  ),
};

export const Height: Story = {
  args: { name: "story-height", label: "Height", edge: "bottom", min: 60, max: 400 },
  render: (args) => (
    <ResizablePane {...args} className="h-[var(--pane-size,8rem)] overflow-auto rounded-md bg-muted p-3 text-sm">
      Drag the lower edge.
    </ResizablePane>
  ),
};
