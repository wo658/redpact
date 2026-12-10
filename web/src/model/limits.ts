import type { RoleLimits } from "../api/types";

// One row of the read-only limits matrix, in words. The
// values come from the command line the runtime builds; this only names them.

export interface ToolPart {
  text: string;
  code?: boolean;
}

export interface LimitsRow {
  writes: string;
  tools: ToolPart[];
  // Redpact commits what the agent wrote; the agent cannot.
  commits: boolean;
  network: string;
  time: string;
}

const fileTools = ["Read", "Grep", "Glob", "Edit", "Write"];
const bashRule = /^Bash\((.+?)(?::\*)?\)$/;
// A plugin skill rule names plugin:skill.
const skillRule = /^Skill\((?:[^:()]+:)?([^()]+)\)$/;

export function limitsRow(r: RoleLimits, timeoutMinutes: number): LimitsRow {
  const named: string[] = [];
  const gitReads: string[] = [];
  const commands: string[] = [];
  const skills: string[] = [];
  for (const t of r.tools) {
    const skill = skillRule.exec(t);
    if (skill) {
      skills.push(skill[1]);
      continue;
    }
    const bash = bashRule.exec(t);
    if (!bash) {
      named.push(t);
      continue;
    }
    if (bash[1].startsWith("git ")) {
      gitReads.push(bash[1].slice(4));
      continue;
    }
    commands.push(bash[1]);
  }
  const tools: ToolPart[] = skills.map((s) => ({ text: `${s} skill` }));
  // Every file tool, writing ones included, reads as one phrase.
  if (fileTools.every((t) => named.includes(t))) {
    tools.push({ text: "File tools" }, ...named.filter((t) => !fileTools.includes(t)).map((t) => ({ text: t, code: true })));
  } else {
    tools.push(...named.map((t) => ({ text: t, code: true })));
  }
  if (gitReads.length > 0) {
    tools.push({ text: `git ${gitReads.join("/")}`, code: true });
  }
  tools.push(...commands.map((c) => ({ text: c, code: true })));
  return {
    writes: r.writes === "worktree" ? "Its worktree" : "Nothing",
    tools,
    commits: r.writes === "worktree",
    network: "None",
    time: `${timeoutMinutes} min`,
  };
}
