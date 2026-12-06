import { Button } from "@openai/apps-sdk-ui/components/Button";
import { useState } from "react";
import { ApiError } from "../../api/client";
import { useClient } from "../../api/context";
import { useSkills } from "../../api/queries";
import type { Project, SkillPlace, SkillTarget } from "../../api/types";
import { installRefusal, placeName, skillView, targetLabel } from "../../model/skills";
import { StateBadge } from "../../ui/StateBadge";
import { Status } from "../../ui/status";

const keyOf = (target: SkillTarget, p: SkillPlace) => `${target}:${p.scope}:${p.repoId ?? ""}`;

// SkillsTab: where the connector skill is installed (decision 0010), by
// coding agent, with Install or Update where Redpact may write. A file
// Redpact did not write is never overwritten.
export function SkillsTab({ project }: { project: Project }) {
  const client = useClient();
  const { data, loading, error, refresh } = useSkills(project.id);
  const [busy, setBusy] = useState<string>();
  const [refusals, setRefusals] = useState<Record<string, string>>({});

  if (!data) {
    return <Status loading={loading} error={error} />;
  }

  const install = async (target: SkillTarget, p: SkillPlace) => {
    const key = keyOf(target, p);
    setBusy(key);
    setRefusals((r) => ({ ...r, [key]: "" }));
    try {
      await client.installSkill({ target, scope: p.scope, repo: p.scope === "repo" ? p.repoId : undefined });
      await refresh();
    } catch (e) {
      const text = installRefusal(e instanceof ApiError ? e.code : String(e));
      setRefusals((r) => ({ ...r, [key]: text }));
    } finally {
      setBusy(undefined);
    }
  };

  return (
    <section className="card" aria-label="Connector skill">
      <table className="ag-table" aria-label="Connector skill">
        <thead className="sr-only">
          <tr className="t-label">
            <th scope="col">Target</th>
            <th scope="col">Where</th>
            <th scope="col">State</th>
            <th scope="col" aria-label="Action" />
          </tr>
        </thead>
        {data.agents.map((a) => (
          <tbody key={a.target} aria-label={targetLabel(a.target)}>
            <tr>
              <th scope="rowgroup" colSpan={4} className="t-label" style={{ background: "var(--surface-2)" }}>
                {targetLabel(a.target)}
              </th>
            </tr>
            {a.places.map((p) => {
              const key = keyOf(a.target, p);
              const name = placeName(p);
              const view = skillView(p.state);
              const refusal = refusals[key];
              const forWhom = p.scope === "user" ? "user scope" : name.name;
              return (
                <tr key={key}>
                  <th scope="row" style={{ whiteSpace: "nowrap" }}>
                    {name.name}{" "}
                    <span className="t-meta" style={{ fontWeight: 400 }}>
                      {name.scope}
                    </span>
                  </th>
                  <td>
                    {p.path ? (
                      <code className="ell" style={{ display: "block", maxWidth: "30vw" }} title={p.path}>
                        {p.path.replace(/^.*?(?=\.(?:agents|claude|codex)\/skills\/)/, "")}
                      </code>
                    ) : (
                      <span className="t-meta">—</span>
                    )}
                  </td>
                  <td>
                    <div className="stack">
                      <StateBadge label={view.label} tone={view.tone} />
                      {view.note && <span className="t-meta">{view.note}</span>}
                      {refusal && (
                        <span className="t-meta tone-fail" role="status">
                          {refusal}
                        </span>
                      )}
                    </div>
                  </td>
                  <td style={{ textAlign: "right" }}>
                    {view.action && (
                      <Button
                        color="secondary"
                        variant="outline"
                        size="sm"
                        pill
                        disabled={busy !== undefined}
                        aria-label={`${view.action} the skill for ${forWhom}`}
                        onClick={() => void install(a.target, p)}
                      >
                        {view.action}
                      </Button>
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        ))}
      </table>
    </section>
  );
}
