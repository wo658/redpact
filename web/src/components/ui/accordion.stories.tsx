import { useEffect, useState } from "react";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { Accordion, AccordionItem, AccordionTrigger, AccordionContent } from "@/components/ui/accordion";

const meta = {
  title: "UI/Accordion",
  component: Accordion,
  tags: ["autodocs"],
  parameters: { layout: "centered" },
  render: (args) => (
    <Accordion {...args} className="w-72 max-w-[85vw]">
      <AccordionItem value="unit">
        <AccordionTrigger>Unit tests</AccordionTrigger>
        <AccordionContent>
          <code>go test ./...</code>
        </AccordionContent>
      </AccordionItem>
      <AccordionItem value="web">
        <AccordionTrigger>Web</AccordionTrigger>
        <AccordionContent>
          <code>npm run check</code>
        </AccordionContent>
      </AccordionItem>
    </Accordion>
  ),
} satisfies Meta<typeof Accordion>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Collapsed: Story = { args: { type: "single", collapsible: true } };
export const Expanded: Story = { args: { type: "single", collapsible: true, defaultValue: "unit" } };

function LateLines() {
  const [lines, setLines] = useState(["Loading"]);
  useEffect(() => {
    const timer = setTimeout(() => setLines(["First line", "Second line", "Third line", "Last line"]), 500);
    return () => clearTimeout(timer);
  }, []);
  return lines.map((line) => <div key={line}>{line}</div>);
}

/** Content that loads after the item opened grows the item instead of being cut. */
export const GrowsAfterOpening: Story = {
  args: { type: "single", collapsible: true, defaultValue: "late" },
  render: (args) => (
    <Accordion {...args} className="w-72 max-w-[85vw]">
      <AccordionItem value="late">
        <AccordionTrigger>Loads late</AccordionTrigger>
        <AccordionContent>
          <LateLines />
        </AccordionContent>
      </AccordionItem>
      <AccordionItem value="next">
        <AccordionTrigger>Next</AccordionTrigger>
        <AccordionContent>Next item</AccordionContent>
      </AccordionItem>
    </Accordion>
  ),
};
