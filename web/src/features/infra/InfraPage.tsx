import { uiCopy } from "../../ui/copy";
import { Toast } from "../../ui/Toast";
import { Network } from "lucide-react";
import { Fragment, useId, type ReactNode } from "react";
import { useDiagram, useStack } from "../../api/queries";
import type { Project, ServiceState, StackService } from "../../api/types";
import type { StateTone } from "../../model/inbox";
import { engineDown, serviceParts } from "../../model/stack";
import { ArtifactFrame } from "../../ui/ArtifactFrame";
import { PageHeader } from "../../ui/PageHeader";
import { StateBadge } from "../../ui/StateBadge";
import { StateMessage } from "../../ui/StateMessage";
import { Status } from "../../ui/status";

// A service down blocks no merge, so it is grey as the design draws it.
const serviceTone: Record<ServiceState, StateTone> = { ready: "pass", starting: "run", down: "idle" };
const serviceLabel: Record<ServiceState, string> = { ready: "Ready", starting: "Starting", down: "Down" };

// InfraPage: an agent-drawn diagram of how the project's services fit
// together, beside the services themselves, so a service's state reads
// against its place in the diagram. Worktree copies of services wait for
// leases, so the page does not list them yet.
export function InfraPage({ project }: { project: Project }) {
  return (
    <div className="page compact-page page-wide page-fill">
      <PageHeader title="Infra" />
      <div className="infra-split">
        <Architecture project={project} />
        <Services projectId={project.id} />
      </div>
    </div>
  );
}

// Half is one side of the page. A half drawn in a frame of its own (the
// diagram) needs no visible title: the frame says what it is.
function Half({ label, className, framed, children }: { label: string; className: string; framed?: boolean; children: ReactNode }) {
  const id = useId();
  return (
    <section className={`infra-half ${className}`} aria-labelledby={id}>
      <h2 className={framed ? "sr-only" : "t-section infra-half-title"} id={id}>
        {label}
      </h2>
      {children}
    </section>
  );
}

function Services({ projectId }: { projectId: string }) {
  const { data, loading, error, refresh } = useStack(projectId);
  if (!data) {
    return (
      <Half label="Services" className="svc-panel">
        <Status loading={loading} error={error} />
      </Half>
    );
  }
  const down = engineDown(data.services);
  return (
    <Half label="Services" className="svc-panel">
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
        // A quiet line where the list would be, so an empty list does not
        // compete with the diagram beside it.
        <p className="svc-empty t-meta">{uiCopy.infraPage.noServices}</p>
      ) : (
        <ul className="svc-list" aria-label="Services">
          {data.services.map((s) => (
            <ServiceRow key={s.name} s={s} />
          ))}
        </ul>
      )}
    </Half>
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
    <Half label="Architecture" className="arch" framed>
      {data === undefined ? (
        <div className="arch-frame">
          <Status loading={loading} error={error} />
        </div>
      ) : data === null ? (
        // The empty diagram keeps the frame a diagram fills, so the half
        // reads as a screen waiting for its page.
        <div className="arch-frame">
          <StateMessage icon={Network} title={uiCopy.infraPage.noDiagram} description={uiCopy.infraPage.diagramInstructions} />
        </div>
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
    </Half>
  );
}
