import type { AgentItem, AgentLimits, AgentRecord } from "../api/types";

// Agents Redpact started before the page opened, newest first, with what
// each said: a merge agent resolving a conflict, an ask agent that answered,
// and a merge agent whose CLI was not signed in. `ago` turns minutes into a
// time. The running one stops when asked.
export function seedAgentRuns(ago: (min: number) => string): { records: AgentRecord[]; outputs: Map<string, AgentItem[]> } {
  const base = { cli: "claude", signIn: "login" } as const;
  const records: AgentRecord[] = [
    { ...base, id: "merge-seed-1", checkoutId: "co-5", role: "merge", state: "running", startedAt: ago(4), endedAt: null, exitCode: null },
    {
      ...base,
      id: "ask-seed-1",
      checkoutId: "co-1",
      role: "ask",
      state: "exited",
      startedAt: ago(9),
      endedAt: ago(8.4),
      exitCode: 0,
      session: "session-seed-1",
      message: "Does the refund keep the original payment's currency?",
      reportVersion: 1,
    },
    {
      ...base,
      id: "merge-seed-2",
      checkoutId: "co-4",
      role: "merge",
      state: "not_signed_in",
      startedAt: ago(80),
      endedAt: ago(79.8),
      exitCode: 1,
    },
  ];
  const outputs = new Map<string, AgentItem[]>([
    [
      "merge-seed-1",
      [
        { kind: "text", text: "Merging feat/coupon-api into main: conflict in src/orders/CheckoutService.kt" },
        { kind: "tool", tool: "Bash", text: "git show :2:src/orders/CheckoutService.kt" },
        { kind: "tool", tool: "Bash", text: "git show :3:src/orders/CheckoutService.kt" },
        { kind: "tool", tool: "Read", text: "src/coupons/CouponService.kt" },
        { kind: "tool", tool: "Edit", text: "src/orders/CheckoutService.kt" },
      ],
    ],
    [
      "ask-seed-1",
      [
        { kind: "tool", tool: "Read", text: "src/refunds/RefundService.kt" },
        { kind: "text", text: "Yes. RefundService copies the currency from the original payment and never converts it." },
      ],
    ],
    ["merge-seed-2", [{ kind: "error", text: "Invalid API key · Please run /login" }]],
  ]);
  return { records, outputs };
}

const gitReads = ["Bash(git diff:*)", "Bash(git status:*)", "Bash(git log:*)", "Bash(git show:*)"];
const fileTools = ["Read", "Grep", "Glob", "Edit", "Write", ...gitReads];

// What GET /api/agents/limits answers: agent.LimitsOf for every role, which
// decision 0007 fixes.
export const mockAgentLimits: AgentLimits = {
  harness: "claude",
  timeoutMinutes: 30,
  unreadable: ["~/.ssh", "~/.aws", "~/.config/gh", "~/.gnupg", "~/.docker"],
  dataFolderUnreadable: true,
  roles: [
    { role: "merge", writes: "worktree", tools: fileTools, denied: ["WebFetch", "WebSearch"], network: "none" },
    {
      role: "infra",
      writes: "worktree",
      tools: [...fileTools, "Bash(redpact stack check:*)"],
      denied: ["WebFetch", "WebSearch"],
      network: "socket",
    },
    {
      role: "ask",
      writes: "nothing",
      tools: ["Read", "Grep", "Glob", ...gitReads],
      denied: ["WebFetch", "WebSearch", "Edit", "Write", "NotebookEdit"],
      network: "none",
    },
  ],
};

// validToken mirrors agent.CheckToken: only the shape is checked.
export function validToken(token: string): boolean {
  return token !== "" && token.length <= 4096 && !/[\s\p{Cc}]/u.test(token);
}
