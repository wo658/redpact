import type { Project } from "../../api/types";
import { PageHeader } from "../../ui/PageHeader";
import { RunsTab } from "./RunsTab";

// AgentsPage: the agents Redpact starts, a list beside the picked run.
// Where the entry skill is installed, how agents sign in and the limits they
// run under are settings of this machine, so Settings shows them.
export function AgentsPage({ project }: { project: Project }) {
  return (
    <div className="page compact-page page-wide page-fill">
      <PageHeader title="Agents" />
      <div id="agents-panel" className="tab-panel is-fill is-split">
        <RunsTab project={project} />
      </div>
    </div>
  );
}
