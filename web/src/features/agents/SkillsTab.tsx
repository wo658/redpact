import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Check, Copy } from "lucide-react";
import { useState } from "react";
import { useSkills } from "../../api/queries";
import type { Project, SkillPlace, SkillTarget } from "../../api/types";
import { placeName, skillView, targetLabel } from "../../model/skills";
import { copyText } from "../../ui/clipboard";
import { StateBadge } from "../../ui/StateBadge";
import { Status } from "../../ui/status";

const keyOf = (target: SkillTarget, p: SkillPlace) => `${target}:${p.scope}:${p.repoId ?? ""}`;

// SkillsTab: where the entry skill is installed, by coding agent. Redpact
// never writes the skill; where it is missing, the row gives the command
// that installs it, run in the repository for a repository's row.
export function SkillsTab({ project }: { project: Project }) {
  const { data, loading, error } = useSkills(project.id);
  const [copied, setCopied] = useState<string>();

  if (!data) {
    return <Status loading={loading} error={error} />;
  }

  const copy = (key: string, command: string) =>
    copyText(command).then(
      () => setCopied(key),
      () => setCopied(undefined),
    );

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
                    {view.install ? (
                      <code className="ell" style={{ display: "block", maxWidth: "30vw" }} title={p.install}>
                        {p.install}
                      </code>
                    ) : p.path ? (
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
                    </div>
                  </td>
                  <td style={{ textAlign: "right" }}>
                    {view.install && (
                      <Button
                        color="secondary"
                        variant="ghost"
                        size="sm"
                        pill
                        uniform
                        aria-label={copied === key ? "Copied" : `Copy the install command for ${forWhom}`}
                        onClick={() => void copy(key, p.install)}
                      >
                        {copied === key ? <Check className="icon" aria-hidden="true" /> : <Copy className="icon" aria-hidden="true" />}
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
