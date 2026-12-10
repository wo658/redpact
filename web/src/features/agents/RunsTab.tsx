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
  const side = useSideSplit({ name: "agent-runs", initial: 600, min: 360, mainMin: 360, side: "left" });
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
      <section className="ag-list" aria-label="Agents Redpact started" style={{ maxHeight: height }}>
        <ul className="ag-rows" aria-label="Agents Redpact started" data-list="main">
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
        </ul>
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
  // One row as the design draws it: the role over its CLI, the branch, the
  // state with what to do under it, start and duration, then Stop.
  return (
    <li className={on ? "ag-row is-on" : "ag-row"} onClick={onPick}>
      <span className="ag-role">
        <button type="button" className="ag-pick" aria-pressed={on} aria-label={`Show ${who}`} onClick={onPick}>
          {r.role}
        </button>
        <span className="t-meta">{r.cli}</span>
      </span>
      <span className="ag-work">
        <BranchName branch={branch} />
        {r.role === "ask" && r.reportVersion !== undefined && <span className="t-meta">v{r.reportVersion}</span>}
      </span>
      <span className="ag-state">
        <StateBadge label={badge.label} tone={badge.tone} />
        {hint && <span className="t-meta">{hint}</span>}
      </span>
      <time className="ag-num" dateTime={r.startedAt}>
        {clock(r.startedAt)}
      </time>
      <span className="ag-num">{elapsed(r.startedAt, r.endedAt ?? now)}</span>
      <span className="ag-stop">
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
      </span>
    </li>
  );
}

// BranchName greys a branch's prefix (feat/, fix/) so the name reads first.
function BranchName({ branch }: { branch: string }) {
  const cut = branch.lastIndexOf("/") + 1;
  return (
    <span className="ell ag-branch">
      {cut > 0 && <span className="branch-prefix">{branch.slice(0, cut)}</span>}
      <span className="branch-name">{branch.slice(cut)}</span>
    </span>
  );
}

function OutputPane({ r, branch, timeout }: { r: AgentRecord; branch: string; timeout: number }) {
  const { data, error } = useAgentOutput(r.id);
  const lines = data ? outputLines(data) : [];
  const sub = r.state === "running" ? `Stops by ${clock(stopsBy(r, timeout))}` : r.endedAt ? `Ended ${clock(r.endedAt)}` : "";
  return (
    <section className="ag-pane" aria-labelledby="agent-pane-title">
      <div className="ag-pane-head">
        <h2 className="ell" id="agent-pane-title">
          {r.role} · {branch}
        </h2>
        {sub && <span className="t-meta">{sub}</span>}
      </div>
      <LogView
        label={`Output of the ${r.role} agent for ${branch}`}
        lines={error ? [`Could not load the output: ${error}`] : lines.length > 0 ? lines : ["No output yet."]}
      />
    </section>
  );
}
