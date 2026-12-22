import type { Meta, StoryObj } from "@storybook/react-vite";
import type { Changes } from "@/api/generated/git";
import { ConflictResolution } from "../conflict-resolution";

const changes: Changes = {
  truncated: false,
  stats: [{ path: "src/waitlist/Notify.kt", insertions: 1, deletions: 5 }],
  files: [
    {
      path: "src/waitlist/Notify.kt",
      status: "modified",
      old: [
        "fun notify(vacancy: Vacancy) {",
        "<<<<<<< feat/vacancy-alerts",
        "    val families = waitlist.front(vacancy.seats)",
        "=======",
        "    val families = waitlist.active()",
        ">>>>>>> main",
        "    families.forEach { mail.send(it, vacancy) }",
        "}",
      ],
      new: [
        "fun notify(vacancy: Vacancy) {",
        "    val families = waitlist.active().take(vacancy.seats)",
        "    families.forEach { mail.send(it, vacancy) }",
        "}",
      ],
    },
  ],
};

const meta = {
  title: "Redpact/Worktree/Conflict resolution",
  component: ConflictResolution,
  tags: ["autodocs"],
  args: {
    repoId: "0",
    open: true,
    read: async () => changes,
    resolution: {
      version: 2,
      into: "main",
      commit: "4f1c2ab98d0e7c6b5a4938271605f4e3d2c1b0a9",
      conflicts: ["src/waitlist/Notify.kt"],
      at: "2026-12-22T10:00:00Z",
    },
  },
} satisfies Meta<typeof ConflictResolution>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Conflicts: Story = {};
export const TestsFixed: Story = { args: { resolution: { ...meta.args.resolution, into: "origin/main", conflicts: [] } } };
export const Unavailable: Story = {
  args: {
    read: async () => {
      throw new Error("gone");
    },
  },
};
