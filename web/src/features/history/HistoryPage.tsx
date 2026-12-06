import { uiCopy } from "../../ui/copy";
import { RepositoryPicker } from "../../ui/RepositoryPicker";
import { History as HistoryIcon } from "lucide-react";
import { useState, type ComponentType } from "react";
import type { Repo } from "../../api/types";
import { routeHref, type HistoryTab } from "../../model/route";
import { PageHeader } from "../../ui/PageHeader";
import { Splitter, useSplit } from "../../ui/split";
import { StateMessage } from "../../ui/StateMessage";
import { Status } from "../../ui/status";
import { Tabs } from "../../ui/Tabs";
import { CommitFileTree } from "./CommitFileTree";
import { CommitInfo } from "./CommitInfo";
import { GraphPane } from "./GraphPane";
import { pickRow, selectRowFor, useGraphData } from "./graphData";

const tabLabels: Record<HistoryTab, string> = { commit: "Commit", changes: "Changes", tree: "File tree" };

// HistoryPage: a repository's commit graph with the agents' worktrees on it,
// and under it the selected commit, its changes and the files at it. The
// shell passes the changes view, which the work pages share.
export function HistoryPage({
  repos,
  defaultRepo,
  initialSha,
  initialCheckout,
  tab,
  changes: Changes,
}: {
  repos: Repo[];
  defaultRepo: string;
  initialSha?: string;
  initialCheckout?: string;
  tab: HistoryTab;
  changes: ComponentType<{ repo: string; sha: string }>;
}) {
  const [repoId, setRepoId] = useState(defaultRepo);
  const repo = repos.find((r) => r.id === repoId) ?? repos[0];
  const [selected, setSelected] = useState(initialSha);
  const [listH, handle] = useSplit(296, 120, 640);
  const { d, loading, error } = useGraphData(repo?.id, true, null);

  const picker = repos.length > 1 && repo && (
    <RepositoryPicker
      repos={repos}
      value={repo.id}
      onChange={(id) => {
        setRepoId(id);
        setSelected(undefined);
      }}
    />
  );

  const hasData = d && repo && d.graph.repo === repo.name && d.graph.commits.length > 0;
  const target = hasData && initialCheckout ? d.itemOf(initialCheckout) : undefined;
  const pick = hasData ? pickRow(d, selected ?? (target ? selectRowFor(d, target) : undefined)) : undefined;
  const row = pick ? d?.rows.find((r) => r.sha === pick) : undefined;

  return (
    <div className="page compact-page page-wide page-fill">
      <PageHeader title="History">{picker}</PageHeader>
      {!d || !repo ? (
        <Status loading={loading} error={error} />
      ) : !hasData ? (
        <section className="page-empty">
          <StateMessage
            icon={HistoryIcon}
            title={`No agent works in ${repo.name} yet`}
            description={uiCopy.historyPage.agentWorktreesAppearHereAlongsideTheirCommits}
          />
        </section>
      ) : (
        <div className="history-panes">
          <section className="card" aria-label={`Commit graph of ${repo.name}`} style={{ flex: "none", height: listH, overflow: "auto" }}>
            <GraphPane d={d} selected={pick} onSelect={(sha) => sha !== pick && setSelected(sha)} />
          </section>
          <Splitter label="Resize commit list" {...handle} />
          {pick && row && (
            <section
              className="card"
              aria-label={`Selected commit ${pick.slice(0, 7)}`}
              style={{ flex: "1 1 0", minHeight: 0, display: "flex", flexDirection: "column", overflow: "hidden" }}
            >
              <div className="card-tabs">
                <Tabs
                  label="Commit"
                  panel="commit-panel"
                  tabs={(Object.keys(tabLabels) as HistoryTab[]).map((t) => ({
                    label: tabLabels[t],
                    href: routeHref({ page: "history", tab: t, repo: repo.id, sha: pick }),
                    current: t === tab,
                  }))}
                />
              </div>
              <div
                id="commit-panel"
                role="tabpanel"
                style={{ flex: "1 1 0", minHeight: 0, display: "flex", flexDirection: "column", overflow: "auto" }}
              >
                {tab === "commit" && (
                  <CommitInfo
                    repo={repo.id}
                    commit={row.commit}
                    wip={Boolean(row.wip)}
                    w={target && !selected ? target : d.owner(pick)}
                    onSelect={setSelected}
                  />
                )}
                {tab === "changes" && <Changes repo={repo.id} sha={pick} />}
                {tab === "tree" && <CommitFileTree repo={repo.id} sha={pick} />}
              </div>
            </section>
          )}
        </div>
      )}
    </div>
  );
}
