import { ApiError } from "../api/client";
import type { SkillTarget, SkillInstall, SkillInstallRequest, SkillPlace, SkillsOverview, SkillState } from "../api/types";
import { mockProjects, mockRepos } from "./projects";

const skillFile = (target: SkillTarget) => `${target === "codex" ? ".agents" : ".claude"}/skills/redpact/SKILL.md`;

export function mockSkills() {
  const states = new Map<string, SkillState>([
    ["claude:user", "installed"],
    [`claude:${mockRepos[0].id}`, "installed"],
    [`claude:${mockRepos[1].id}`, "update_available"],
    [`claude:${mockRepos[2].id}`, "conflict"],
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
        const places: SkillPlace[] = [{ scope: "user", path: `~/${file}`, state: stateOf(`${target}:user`) }];
        for (const id of repoIds) {
          const r = mockRepos.find((x) => x.id === id)!;
          places.push({ scope: "repo", repoId: r.id, repoName: r.name, path: `${r.path}/${file}`, state: stateOf(`${target}:${id}`) });
        }
        return { target, places };
      });
      return { agents };
    },

    // Refuses what the runtime refuses and never overwrites a foreign file.
    install(req: SkillInstallRequest): SkillInstall {
      if (req.target !== "claude" && req.target !== "codex") {
        throw new ApiError("not_supported", 501);
      }
      if ((req.scope === "repo") !== Boolean(req.repo)) {
        throw new ApiError("invalid_request", 400);
      }
      const file = skillFile(req.target);
      let key = `${req.target}:user`;
      let path = `~/${file}`;
      if (req.scope === "repo") {
        const r = mockRepos.find((x) => x.id === req.repo);
        if (!r) {
          throw new ApiError("not_found", 404);
        }
        key = `${req.target}:${r.id}`;
        path = `${r.path}/${file}`;
      }
      const before = stateOf(key);
      if (before === "conflict") {
        throw new ApiError("skill_conflict", 409);
      }
      states.set(key, "installed");
      const action = before === "installed" ? "unchanged" : before === "update_available" ? "updated" : "created";
      return { ...req, path, action };
    },
  };
}
