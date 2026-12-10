import { uiCopy } from "../../ui/copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Bot } from "lucide-react";
import { useEffect, useState } from "react";
import { useClient } from "../../api/context";
import { useAgentLimits, useAgentOutput, useCheckouts, useProjectAgents } from "../../api/queries";
import type { AgentRecord, Project } from "../../api/types";
import { elapsed, newestFirst, outputLines, runBadge, runHint, stopsBy } from "../../model/runs";
import { LogView } from "../../ui/LogView";
import { SideSplitter, Splitter, useSideSplit, useSplit } from "../../ui/split";
import { StateBadge } from "../../ui/StateBadge";
import { StateMessage } from "../../ui/StateMessage";
import { Status } from "../../ui/status";

// The runtime's default limit, until the runtime's limits answer.
const defaultTimeout = 30;

const clock = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });

// useNow ticks, so a running agent's duration grows.
function useNow(ms: number): string {
  const [now, setNow] = useState(() => new Date().toISOString());
  useEffect(() => {
    const t = setInterval(() => setNow(new Date().toISOString()), ms);
    return () => clearInterval(t);
  }, [ms]);
  return now;
}

// RunsTab: every agent Redpact started for the project's worktrees,
// newest first, and what the picked one said.
export function RunsTab({ project }: { project: Project }) {
  const checkouts = useCheckouts();
  const mine = (checkouts.data ?? []).filter((c) => c.projectId === project.id);
  const agents = useProjectAgents(mine.map((c) => c.id));
  const limits = useAgentLimits();
  const [picked, setPicked] = useState<string>();
  const [height, split] = useSplit(200, 120, 640);
  const side = useSideSplit({ name: "agent-runs", initial: 520, min: 360, mainMin: 360, side: "left" });
  const now = useNow(15_000);

  if (!checkouts.data || (mine.length > 0 && !agents.data)) {
    return <Status loading={checkouts.loading || agents.loading} error={checkouts.error ?? agents.error} />;
  }
  const runs = newestFirst(agents.data ?? []);
  if (runs.length === 0) {
    return (
      <section className="page-empty">
        <StateMessage icon={Bot} title={uiCopy.runsTab.noAgentRunsYet} description={uiCopy.runsTab.agentsStartedByRedpactAppearHere} />
      </section>
    );
  }
  const branchOf = (r: AgentRecord) => mine.find((c) => c.id === r.checkoutId)?.branch ?? r.checkoutId;
  const current = runs.find((r) => r.id === picked) ?? runs[0];
  const timeout = limits.data?.timeoutMinutes ?? defaultTimeout;

  return (
    <div className="runs-layout" style={side.style}>
      <section className="card ag-list" aria-label="Agents Redpact started" style={{ maxHeight: height }}>
        <table className="ag-table ag-runs" aria-label="Agents Redpact started" data-list="main">
          <thead className="sr-only">
            <tr className="t-label">
              <th scope="col">Role</th>
              <th scope="col">Work</th>
              <th scope="col" className="c-opt">
                CLI
              </th>
              <th scope="col">State</th>
              <th scope="col">Started</th>
              <th scope="col" className="c-opt">
                Duration
              </th>
              <th scope="col" aria-label="Action" />
            </tr>
          </thead>
          <tbody>
            {runs.map((r) => (
              <RunRow
                key={r.id}
                r={r}
                branch={branchOf(r)}
                now={now}
                on={r.id === current.id}
                onPick={() => setPicked(r.id)}
                onStopped={agents.refresh}
              />
            ))}
          </tbody>
        </table>
      </section>
      <Splitter label="Resize agent list" {...split} />
      <SideSplitter label="Resize run list width" {...side} />
      <OutputPane r={current} branch={branchOf(current)} timeout={timeout} />
    </div>
  );
}

function RunRow({
  r,
  branch,
  now,
  on,
  onPick,
  onStopped,
}: {
  r: AgentRecord;
  branch: string;
  now: string;
  on: boolean;
  onPick: () => void;
  onStopped: () => void;
}) {
  const client = useClient();
  const [stopping, setStopping] = useState(false);
  const badge = runBadge(r.state);
  const hint = runHint(r);
  const who = `the ${r.role} agent for ${branch}`;
  const stop = async () => {
    setStopping(true);
    try {
      await client.stopAgent(r.id);
    } catch {
      // It ended on its own meanwhile; the list says how.
    } finally {
      setStopping(false);
      onStopped();
    }
  };
  return (
    <tr className={on ? "is-on" : undefined} onClick={onPick}>
      <td>
        <button type="button" className="ag-pick" aria-pressed={on} aria-label={`Show ${who}`} onClick={onPick}>
          {r.role}
        </button>
      </td>
      <td>
        <code>{branch}</code>
        {r.role === "ask" && r.reportVersion !== undefined && <span className="t-meta"> v{r.reportVersion}</span>}
      </td>
      <td className="c-opt">{r.cli}</td>
      <td>
        <span className="stack">
          <StateBadge label={badge.label} tone={badge.tone} />
          {hint && <span className="t-meta">{hint}</span>}
        </span>
      </td>
      <td className="t-num">
        <time dateTime={r.startedAt}>{clock(r.startedAt)}</time>
      </td>
      <td className="t-num c-opt">{elapsed(r.startedAt, r.endedAt ?? now)}</td>
      <td style={{ textAlign: "right" }}>
        {r.state === "running" && (
          <Button
            color="secondary"
            variant="outline"
            size="sm"
            pill
            disabled={stopping}
            aria-label={`Stop ${who}`}
            onClick={(e) => {
              e.stopPropagation();
              void stop();
            }}
          >
            Stop
          </Button>
        )}
      </td>
    </tr>
  );
}

function OutputPane({ r, branch, timeout }: { r: AgentRecord; branch: string; timeout: number }) {
  const { data, error } = useAgentOutput(r.id);
  const lines = data ? outputLines(data) : [];
  const sub = r.state === "running" ? `Stops by ${clock(stopsBy(r, timeout))}` : r.endedAt ? `Ended ${clock(r.endedAt)}` : "";
  return (
    <section className="card ag-pane" aria-labelledby="agent-pane-title" style={{ flex: "1 1 0", minHeight: 160 }}>
      <div className="card-head">
        <div style={{ display: "flex", flexDirection: "column", minWidth: 0 }}>
          <h2 className="t-section ell" id="agent-pane-title">
            {r.role} · {branch}
          </h2>
          {sub && <span className="t-meta">{sub}</span>}
        </div>
      </div>
      <LogView
        label={`Output of the ${r.role} agent for ${branch}`}
        lines={error ? [`Could not load the output: ${error}`] : lines.length > 0 ? lines : ["No output yet."]}
      />
    </section>
  );
}
