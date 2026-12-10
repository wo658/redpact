import type { Project } from "../../api/types";
import { agentsTabs, routeHref, type AgentsTab } from "../../model/route";
import { PageHeader } from "../../ui/PageHeader";
import { Tabs } from "../../ui/Tabs";
import { PermissionsTab } from "./PermissionsTab";
import { RunsTab } from "./RunsTab";
import { SkillsTab } from "./SkillsTab";

const tabLabels: Record<AgentsTab, string> = { runs: "Runs", skills: "Skills", permissions: "Permissions" };

// AgentsPage: the agents Redpact starts (Runs), where the entry skill is
// installed (Skills), and what each agent may do (Permissions).
export function AgentsPage({ project, tab }: { project: Project; tab: AgentsTab }) {
  return (
    <div className={tab === "runs" ? "page compact-page page-wide page-fill" : "page compact-page"}>
      <PageHeader
        title="Agents"
        views={
          <Tabs
            label="Agents"
            panel="agents-panel"
            tabs={agentsTabs.map((t) => ({ label: tabLabels[t], href: routeHref({ page: "agents", tab: t }), current: t === tab }))}
          />
        }
      />
      <div
        id="agents-panel"
        role="tabpanel"
        aria-label={tabLabels[tab]}
        className={tab === "runs" ? "tab-panel is-fill is-split" : "tab-panel is-fill"}
      >
        {tab === "runs" && <RunsTab project={project} />}
        {tab === "skills" && <SkillsTab project={project} />}
        {tab === "permissions" && <PermissionsTab />}
      </div>
    </div>
  );
}
