import { uiCopy } from "../../ui/copy";
import { Toast } from "../../ui/Toast";
import { Database, Network } from "lucide-react";
import { Fragment } from "react";
import { useDiagram, useStack } from "../../api/queries";
import type { Project, ServiceState, StackService } from "../../api/types";
import type { StateTone } from "../../model/inbox";
import { infraTabs, routeHref, type InfraTab } from "../../model/route";
import { engineDown, serviceParts } from "../../model/stack";
import { ArtifactFrame } from "../../ui/ArtifactFrame";
import { PageHeader } from "../../ui/PageHeader";
import { StateBadge } from "../../ui/StateBadge";
import { StateMessage } from "../../ui/StateMessage";
import { Status } from "../../ui/status";
import { Tabs } from "../../ui/Tabs";

const tabLabels: Record<InfraTab, string> = { services: "Services", architecture: "Architecture" };
// A service down blocks no merge, so it is grey as the design draws it.
const serviceTone: Record<ServiceState, StateTone> = { ready: "pass", starting: "run", down: "idle" };
const serviceLabel: Record<ServiceState, string> = { ready: "Ready", starting: "Starting", down: "Down" };

// InfraPage: the project's services and an agent-drawn
// diagram of how they fit together. Worktree copies of services wait
// for leases, so the page does not list them yet.
export function InfraPage({ project, tab }: { project: Project; tab: InfraTab }) {
  return (
    <div className={tab === "architecture" ? "page compact-page page-wide page-fill" : "page compact-page page-wide"}>
      <PageHeader
        title="Infra"
        views={
          <Tabs
            label="Infra"
            panel="infra-panel"
            tabs={infraTabs.map((t) => ({ label: tabLabels[t], href: routeHref({ page: "infra", tab: t }), current: t === tab }))}
          />
        }
      />
      {tab === "architecture" ? <Architecture project={project} /> : <Services projectId={project.id} />}
    </div>
  );
}

function Services({ projectId }: { projectId: string }) {
  const { data, loading, error, refresh } = useStack(projectId);
  if (!data) {
    return (
      <div id="infra-panel" role="tabpanel" aria-label="Services" className="tab-panel svc-panel is-centered">
        <Status loading={loading} error={error} />
      </div>
    );
  }
  const down = engineDown(data.services);
  return (
    <div
      id="infra-panel"
      role="tabpanel"
      aria-label="Services"
      className={data.services.length === 0 ? "tab-panel svc-panel is-centered" : "tab-panel svc-panel"}
    >
      {down && (
        // Grey, as the design draws it: no test of this work failed; the
        // engine is away, and the note stays until it is back.
        <Toast
          color="warning"
          persist
          title={down}
          description={uiCopy.infraPage.dockerUnavailable}
          actions={
            <button type="button" className="toast-link" onClick={refresh}>
              Check again
            </button>
          }
        />
      )}
      {data.services.length === 0 ? (
        <StateMessage icon={Database} title={uiCopy.infraPage.noServices} description={uiCopy.infraPage.servicesInstructions} />
      ) : (
        <ul className="svc-list" aria-label="Services">
          {data.services.map((s) => (
            <ServiceRow key={s.name} s={s} />
          ))}
        </ul>
      )}
    </div>
  );
}

function ServiceRow({ s }: { s: StackService }) {
  return (
    <li className="svc-row" aria-label={s.name}>
      <span className="svc-name">
        <span className="svc-title">{s.name}</span>
        <span className="t-meta ell">
          {serviceParts(s).map((p, i) => (
            <Fragment key={i}>
              {i > 0 && " · "}
              {p.mono ? <span className="mono">{p.text}</span> : p.text}
            </Fragment>
          ))}
        </span>
      </span>
      <StateBadge label={serviceLabel[s.state]} tone={serviceTone[s.state]} />
    </li>
  );
}

const when = (iso: string) => new Date(iso).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" });

function Architecture({ project }: { project: Project }) {
  const { data, loading, error } = useDiagram(project.id);
  return (
    <div id="infra-panel" role="tabpanel" aria-label="Architecture" className="arch">
      {data === undefined ? (
        <Status loading={loading} error={error} />
      ) : data === null ? (
        <section className="card">
          <StateMessage icon={Network} title={uiCopy.infraPage.noDiagram} description={uiCopy.infraPage.diagramInstructions} />
        </section>
      ) : (
        <ArtifactFrame
          title={`${project.name} architecture`}
          src={data.url}
          sandbox=""
          meta={
            <span className="t-meta">
              Updated <time dateTime={data.updatedAt}>{when(data.updatedAt)}</time>
            </span>
          }
        />
      )}
    </div>
  );
}
