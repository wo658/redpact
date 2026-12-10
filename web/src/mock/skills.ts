import { ApiError } from "../api/client";
import type { SkillScope, SkillTarget, SkillPlace, SkillsOverview, SkillState } from "../api/types";
import { mockProjects, mockRepos } from "./projects";

const skillFile = (target: SkillTarget) => `${target === "codex" ? ".agents" : ".claude"}/skills/redpact/SKILL.md`;

// installCommand mirrors setup.InstallCommand: Redpact never writes the
// skill, it only says how to install it.
const installCommand = (target: SkillTarget, scope: SkillScope) =>
  `npx skills add wo658/redpact --skill redpact -a ${target === "codex" ? "codex" : "claude-code"}${scope === "user" ? " -g" : ""}`;

export function mockSkills() {
  const states = new Map<string, SkillState>([
    ["claude:user", "installed"],
    [`claude:${mockRepos[0].id}`, "installed"],
    [`claude:${mockRepos[2].id}`, "no_worktree"],
  ]);
  const stateOf = (key: string): SkillState => states.get(key) ?? "not_installed";

  return {
    list(projectId?: string): SkillsOverview {
      let repoIds: string[] = [];
      if (projectId) {
        const p = mockProjects.find((x) => x.id === projectId);
        if (!p) {
          throw new ApiError("not_found", 404);
        }
        repoIds = p.repoIds;
      }
      const agents = (["claude", "codex"] as const).map((target) => {
        const file = skillFile(target);
        const places: SkillPlace[] = [
          { scope: "user", path: `~/${file}`, state: stateOf(`${target}:user`), install: installCommand(target, "user") },
        ];
        for (const id of repoIds) {
          const r = mockRepos.find((x) => x.id === id)!;
          const state = stateOf(`${target}:${id}`);
          places.push({
            scope: "repo",
            repoId: r.id,
            repoName: r.name,
            path: state === "no_worktree" ? undefined : `${r.path}/${file}`,
            state,
            install: installCommand(target, "repo"),
          });
        }
        return { target, places };
      });
      return { agents };
    },
  };
}
