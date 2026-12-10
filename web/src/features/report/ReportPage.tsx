import { uiCopy } from "../../ui/copy";
import { ReportToolbar } from "../../ui/reportToolbar";
import { createPortal } from "react-dom";
import { Toast } from "../../ui/Toast";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Select } from "@openai/apps-sdk-ui/components/Select";
import { Copy, FileText, RotateCw } from "lucide-react";
import { useContext, useMemo, useState } from "react";
import { useChanges, useCheckout, useReport } from "../../api/queries";
import type { ChangeRequest, Delivery, Report } from "../../api/types";
import { deliveryHeadline, deliveryInProgress, deliveryReasonText, standingDelivery } from "../../model/delivery";
import { routeHref } from "../../model/route";
import { splitRequests } from "../../model/report";
import { type ReportData, reportChanges } from "../../model/reportDocument";
import { copyText } from "../../ui/clipboard";
import { StateMessage } from "../../ui/StateMessage";
import { Status } from "../../ui/status";
import { ReportFrame } from "./ReportFrame";

// ReportPage is a piece of work's Report tab: the agent's report beside the
// Ask panel. The report is the summary text the agent submitted; delivery
// updates and open change requests appear as notifications. The header's
// actions live in the work page.

const when = (iso: string) => new Date(iso).toLocaleString("en-GB", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

export function ReportPage({ checkoutId }: { checkoutId: string }) {
  const report = useReport(checkoutId);
  const checkout = useCheckout(checkoutId);
  const r = report.data;

  if (report.error) {
    return (
      <section className="artifact" aria-label="Report">
        <div className="report-body report-state">
          <StateMessage
            kind="error"
            title={uiCopy.reportPage.theReportDidntLoad}
            description={<code>{report.error}</code>}
            action={
              <Button color="primary" size="sm" pill onClick={report.refresh}>
                <RotateCw className="icon" aria-hidden="true" />
                Try again
              </Button>
            }
          />
        </div>
      </section>
    );
  }
  if (!r) {
    return <Status loading={report.loading} error={undefined} />;
  }

  // The report stores the delivery; its place in the merge queue lives
  // only in the runtime, which the checkout carries.
  const standing = standingDelivery(r.delivery, r.state);
  const position = standing.state === "queued" ? checkout.data?.delivery?.position : undefined;
  const delivery = position ? { ...standing, position } : standing;
  const { open } = splitRequests(r.changeRequests);
  const notes = (
    <>
      {delivery.state !== "none" && (
        <DeliveryNote
          key={JSON.stringify(delivery)}
          checkoutId={checkoutId}
          d={delivery}
          branch={checkout.data?.branch ?? r.facts.branch}
        />
      )}
      {open.length > 0 && <OpenRequests key={JSON.stringify(open)} requests={open} />}
    </>
  );

  if (!r.summary) {
    return (
      <>
        {notes}
        <section className="card">
          <StateMessage icon={FileText} title={uiCopy.reportPage.noReportYet} description={uiCopy.reportPage.waitingForTheAgentsReport} />
        </section>
      </>
    );
  }

  return (
    <>
      {notes}
      <ReportCard r={r} summary={r.summary} />
    </>
  );
}

// Show the latest summary until the reviewer selects an earlier version.
function ReportCard({ r, summary }: { r: Report; summary: NonNullable<Report["summary"]> }) {
  const [picked, setPicked] = useState<number | null>(null);
  // A new version replaces the pick: the latest is what waits for a decision.
  const version = picked !== null && picked < r.version ? picked : r.version;
  const current = version === r.version;
  const text = current ? summary.text : (r.versions.find((v) => v.version === version)?.summary ?? "");
  const changes = useChanges(r.checkoutId);
  const switchable = r.versions.length > 1;
  const page = current && text !== "" && summary.format !== "text" ? summary.format : null;
  const data = useMemo<ReportData>(
    () => ({ version: r.version, state: r.state, facts: r.facts, changes: changes.data ? reportChanges(changes.data) : null }),
    [r.version, r.state, r.facts, changes.data],
  );

  const toolbar = useContext(ReportToolbar);
  // The version and Copy are one group, the tab's own tools, as the design
  // draws them; a report written on older code marks its version with a dot.
  const group = (
    <span className="tool-group" role="group" aria-label="Tab tools">
      <span
        className="report-version-slot"
        title={current && summary.stale ? uiCopy.reportPage.theWorktreeChangedAfterThisReportWas : undefined}
      >
        {switchable ? (
          <Select
            size="sm"
            variant="ghost"
            pill
            block={false}
            align="start"
            listMinWidth={200}
            value={String(version)}
            options={versionOptions(r)}
            onChange={(o) => setPicked(Number(o.value))}
            dropdownIconType="chevronDown"
            TriggerView={VersionTrigger}
          />
        ) : (
          <span className="report-version">v{r.version}</span>
        )}
        {current && summary.stale && <span className="stale-dot" role="img" aria-label={uiCopy.reportPage.writtenOnOlderCode} />}
      </span>
      <Button
        color="secondary"
        variant="ghost"
        size="sm"
        pill
        uniform
        aria-label="Copy the report"
        disabled={text === ""}
        onClick={() => {
          copyText(text).catch(() => {});
        }}
      >
        <Copy className="icon" aria-hidden="true" />
      </Button>
    </span>
  );
  return (
    <section className="artifact" aria-label={`Report, version ${version}`}>
      {toolbar ? createPortal(group, toolbar) : <div className="artifact-bar">{group}</div>}
      {/* Only the latest version's format is on record; earlier ones show as text. */}
      {page && !changes.loading ? (
        <ReportFrame key={version} checkoutId={r.checkoutId} text={text} format={page} data={data} />
      ) : page ? (
        <Status loading error={undefined} />
      ) : (
        <div className="report-body">
          {!text ? <p className="t-meta">{uiCopy.reportPage.thisVersionsTextWasNotKept}</p> : <div className="report-text">{text}</div>}
        </div>
      )}
    </section>
  );
}

// versionOptions lists a report's versions newest first, each with when it
// came in, so a long history stays one control.
function versionOptions(r: Report) {
  return r.versions.toReversed().map((v) => ({
    value: String(v.version),
    label: `v${v.version}`,
    description: v.version === r.version ? `Latest · ${when(v.submittedAt)}` : when(v.submittedAt),
  }));
}

// VersionTrigger names the dropdown for screen readers: its trigger is no
// labelable element, so a <label> around it would not reach it.
function VersionTrigger({ label }: { label: string }) {
  return (
    <>
      <span className="sr-only">Report version </span>
      {label}
    </>
  );
}

const deliveryColor = (d: Delivery) =>
  deliveryInProgress(d.state) ? "info" : d.state === "merged" || d.state === "pr_open" ? "success" : "danger";

// DeliveryNote says where the merge manager stands with this work.
function DeliveryNote({ d, branch, checkoutId }: { checkoutId: string; d: Delivery; branch: string }) {
  const reason = [deliveryReasonText(d), d.detail].filter(Boolean).join(" ");
  return (
    <Toast
      color={deliveryColor(d)}
      busy={deliveryInProgress(d.state) && d.state !== "queued"}
      title={deliveryHeadline(d, branch)}
      description={
        reason || d.conflicts.length > 0 || d.url || d.runId ? (
          <>
            {reason}
            {d.runId && (
              <p>
                <a href={routeHref({ page: "work", checkout: checkoutId, tab: "tests", run: d.runId })}>View log</a>
              </p>
            )}
            {d.url && (
              <p>
                <a href={d.url} target="_blank" rel="noreferrer">
                  {d.url}
                </a>
              </p>
            )}
            {d.conflicts.length > 0 && (
              <ul className="mono t-meta" aria-label="Conflicted paths">
                {d.conflicts.map((p) => (
                  <li key={p}>{p}</li>
                ))}
              </ul>
            )}
          </>
        ) : undefined
      }
    />
  );
}

// OpenRequests are the change requests the agent has not answered yet; the
// one Redpact adds after a conflict says so.
function OpenRequests({ requests }: { requests: ChangeRequest[] }) {
  return (
    <Toast
      color="warning"
      title={requests.length === 1 ? uiCopy.reportPage.aChangeRequestIsOpen : `${requests.length} change requests are open`}
      description={
        <ul className="requests" aria-label="Open change requests">
          {requests.map((c) => (
            <li key={c.id}>
              <span className="t-meta">
                #{c.id} · <span>{c.by === "redpact" ? "From Redpact" : "From you"}</span> · {when(c.at)}
              </span>
              <p className="report-text">{c.body}</p>
            </li>
          ))}
        </ul>
      }
    />
  );
}
