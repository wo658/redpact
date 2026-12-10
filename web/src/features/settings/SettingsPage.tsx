import { uiCopy } from "../../ui/copy";
import { Badge } from "@openai/apps-sdk-ui/components/Badge";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { SegmentedControl } from "@openai/apps-sdk-ui/components/SegmentedControl";
import { Menu } from "@openai/apps-sdk-ui/components/Menu";
import { Check, ChevronRight, ChevronsUpDown, Copy } from "lucide-react";
import { Fragment, useEffect, useState, type ComponentType, type ReactNode } from "react";
import {
  useAgentLimits,
  useEnvironment,
  useHealth,
  useLocalValues,
  useMachine,
  useRepoTests,
  useSkills,
  useStack,
  useUpdate,
} from "../../api/queries";
import { useClient } from "../../api/context";
import type { AgentLimits, DeclaredTest, MachineSettings, Project, Repo, RepoTests, SkillAgent } from "../../api/types";
import { limitsRow } from "../../model/limits";
import { routeHref, settingsTabs, type SettingsTab } from "../../model/route";
import { skillSummary } from "../../model/skills";
import { Status } from "../../ui/status";
import { DEFAULT_TEXT_SCALE, TEXT_SCALES, scaleLabel, type TextScale } from "../../model/textSize";
import { copyText } from "../../ui/clipboard";
import { PageHeader } from "../../ui/PageHeader";
import { resetSplits, savedSplits } from "../../ui/split";
import { Tabs } from "../../ui/Tabs";
import { forgetPush, pushConsents } from "../../ui/pushConsent";
import { useTextScale } from "./textScale";
import { THEMES, useTheme, type ThemeChoice } from "./theme";

const tabLabels: Record<SettingsTab, string> = { repository: "Repository", app: "App" };

// Settings, in two tabs: Repository shows what a repository's
// .redpact/settings.json says, App what holds for every repository: this
// browser, the agents and this machine's config.json. Settings files
// change through agents and review, so their rows only show what they say.
// SignInGroup shows how agents sign in; the shell passes it, since a
// feature never imports another.
export type SignInGroup = ComponentType<{ group?: boolean }>;

export function SettingsPage({ project, repos, tab, signIn }: { project: Project; repos: Repo[]; tab: SettingsTab; signIn: SignInGroup }) {
  return (
    <div className="page compact-page page-read">
      <PageHeader
        title="Settings"
        views={
          <Tabs
            label="Settings"
            panel="settings-panel"
            tabs={settingsTabs.map((t) => ({ label: tabLabels[t], href: routeHref({ page: "settings", tab: t }), current: t === tab }))}
          />
        }
      />
      <div id="settings-panel" role="tabpanel" aria-label={tabLabels[tab]} className="set-panel">
        {tab === "repository" ? (
          <RepositoryTab project={project} repos={repos} />
        ) : (
          <AppTab project={project} repos={repos} signIn={signIn} />
        )}
      </div>
    </div>
  );
}

// Group: a titled card of rows, with a control beside the title.
function Group({
  id,
  title,
  note,
  control,
  children,
}: {
  id: string;
  title: string;
  note?: ReactNode;
  control?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section aria-labelledby={id}>
      <div className="section-title set-title">
        <h3 className="t-body t-strong" id={id}>
          {title}
        </h3>
        {control}
      </div>
      {note && <p className="t-meta set-note">{note}</p>}
      <ul className="list set-list">{children}</ul>
    </section>
  );
}

// Row: a setting's name, what it holds, and its control or state.
function Row({ label, main, end }: { label: string; main?: ReactNode; end?: ReactNode }) {
  return (
    <li className="list-row set-row" aria-label={label}>
      <span className="t-strong">{label}</span>
      <span className="set-main">{main}</span>
      <span className="set-end">{end}</span>
    </li>
  );
}

// Named: a row led by a name too long for the label column.
function Named({ name, note, end }: { name: string; note: ReactNode; end?: ReactNode }) {
  return (
    <li className="list-row set-row set-named" aria-label={name}>
      <span className="set-main">
        <code className="ell t-strong">{name}</code>
        <span className="t-meta">{note}</span>
      </span>
      <span className="set-end">{end}</span>
    </li>
  );
}

function Code({ children }: { children: string }) {
  return (
    <code className="ell" title={children}>
      {children}
    </code>
  );
}

function Chips({ items }: { items: string[] }) {
  return (
    <span className="set-chips">
      {items.map((i) => (
        <code key={i} className="set-chip">
          {i}
        </code>
      ))}
    </span>
  );
}

// Facts: the details of one row as name and value pairs.
type Fact = { name: string; value: ReactNode };

function Facts({ items }: { items: Fact[] }) {
  if (items.length === 0) {
    return null;
  }
  return (
    <dl className="kv set-kv">
      {items.map((f) => (
        <div key={f.name} className="set-kv-row">
          <dt>{f.name}</dt>
          <dd>{f.value}</dd>
        </div>
      ))}
    </dl>
  );
}

function Meta({ children }: { children: ReactNode }) {
  return <span className="t-meta">{children}</span>;
}

// Where a value comes from: the repository's settings win over the
// machine's config.json, which wins over Redpact's default. Each is a grey
// tag; the word says which.
type Source = "repository" | "machine" | "default";

function SourceBadge({ source }: { source: Source }) {
  if (source === "repository") {
    return (
      <Badge color="secondary" size="sm" variant="outline">
        Repository
      </Badge>
    );
  }
  if (source === "machine") {
    return (
      <Badge color="secondary" size="sm" variant="outline">
        This machine
      </Badge>
    );
  }
  return (
    <Badge color="secondary" size="sm" variant="outline">
      Default
    </Badge>
  );
}

// pick returns the value in effect and where it comes from.
function pick<T>(repo: T | undefined, machine: T | undefined, fallback: T): [T, Source] {
  if (repo !== undefined && repo !== "") {
    return [repo, "repository"];
  }
  if (machine !== undefined && machine !== "") {
    return [machine, "machine"];
  }
  return [fallback, "default"];
}

// duration shortens Go's "30m0s" to "30m".
function duration(d: string): string {
  return d.replace(/(m|h)0s$/, "$1").replace(/h0m$/, "h");
}

const deliveryLabels = { merge: "Merge locally", pr: uiCopy.settingsPage.openPullRequest } as const;
const formatLabels: Record<string, string> = {
  html: "HTML page",
  markdown: "Markdown",
  any: uiCopy.settingsPage.reportFormat,
};

// ---------- Repository tab ----------

function RepositoryTab({ project, repos }: { project: Project; repos: Repo[] }) {
  const { data: stack } = useStack(project.id);
  const [repoId, setRepoId] = useState(project.stackRepoId);
  const repo = repos.find((r) => r.id === repoId) ?? repos[0];
  const names = (stack?.services ?? []).map((s) => s.name);
  return (
    <>
      <section aria-labelledby="scope-project" className="set-scope">
        <h2 className="t-section" id="scope-project">
          Project · {project.name}
        </h2>
        <div className="list set-list">
          <a className="list-row set-row" href={routeHref({ page: "infra", tab: "services" })}>
            <span className="t-strong">Services</span>
            <span className={names.length > 0 ? "ell" : "ell t-meta"}>{stack ? names.join(", ") || "None listed" : "…"}</span>
            <ChevronRight className="icon" aria-hidden="true" />
          </a>
        </div>
      </section>
      {repo && (
        <section aria-labelledby="scope-repo" className="set-scope">
          <div className="section-title set-title">
            <h2 className="t-section" id="scope-repo">
              Repository
            </h2>
            {/* A choice inside a view: a pop-up button, not a second row of segments. */}
            {repos.length > 1 && (
              <Menu>
                <Menu.Trigger>
                  <Button color="secondary" variant="outline" size="sm" pill className="popup-button" title="Repository">
                    {repo.name}
                    <ChevronsUpDown className="icon icon-sm" aria-hidden="true" />
                  </Button>
                </Menu.Trigger>
                <Menu.Content align="end" minWidth={180}>
                  <Menu.RadioGroup<string> value={repo.id} onChange={setRepoId}>
                    {repos.map((r) => (
                      <Menu.RadioItem key={r.id} value={r.id}>
                        {r.name}
                      </Menu.RadioItem>
                    ))}
                  </Menu.RadioGroup>
                </Menu.Content>
              </Menu>
            )}
          </div>
          <RepoSettings key={repo.id} repo={repo} />
        </section>
      )}
    </>
  );
}

// RepoSettings: what a repository's settings declare, read from its main
// worktree. A worktree can hold other settings until it is merged.
function RepoSettings({ repo }: { repo: Repo }) {
  const { data, error } = useRepoTests(repo.id);
  const { data: machine } = useMachine();
  const note = error
    ? `Could not read them: ${error}.`
    : !data
      ? "Reading…"
      : !data.found
        ? uiCopy.settingsPage.missingSettings
        : !data.valid
          ? `The settings cannot be used: ${data.error}`
          : "";
  return (
    <>
      <p className="t-meta set-note">
        {uiCopy.settingsPage.settingsSource(
          <code>{repo.name}/.redpact/settings.json</code>,
          <a href={routeHref({ page: "setup" })}>Set up</a>,
        )}
      </p>
      <TestsGroup data={note ? undefined : data} note={note || "Reading…"} repo={repo} />
      {!note && data && (
        <>
          <AppUnderTest data={data} repo={repo} />
          <WorkspaceGroup data={data} />
          <ReportsGroup data={data} machine={machine} repo={repo} />
          <DeliveryGroup data={data} machine={machine} />
        </>
      )}
      <LocalValues repo={repo} />
    </>
  );
}

// TestsGroup stays one element while the settings load, so the rows
// replace the note in place.
function TestsGroup({ data, note, repo }: { data?: RepoTests; note: string; repo: Repo }) {
  return (
    <Group id="s-tests" title="Tests" note={uiCopy.settingsPage.defaultTests}>
      {!data && <Row label={repo.name} main={<Meta>{note}</Meta>} />}
      {data?.tests.length === 0 && <Row label="None" main={<Meta>{uiCopy.settingsPage.noTests}</Meta>} />}
      {data?.tests.map((t) => (
        <Row
          key={t.name}
          label={t.name}
          main={
            <>
              <Code>{t.command}</Code>
              <Meta>
                {t.mode}
                {t.dir ? ` · in ${t.dir}` : ""} · stops after {duration(t.timeout)}
              </Meta>
              <Facts items={testFacts(t)} />
            </>
          }
          end={<Meta>{t.default ? "Runs by default" : "Only by name"}</Meta>}
        />
      ))}
      {data?.warnings.map((w) => (
        <Row key={`warning:${w}`} label="Warning" main={<span className="t-meta tone-warn">{w}</span>} />
      ))}
    </Group>
  );
}

function testFacts(t: DeclaredTest): Fact[] {
  const out: Fact[] = [];
  if (t.uses?.length) {
    out.push({ name: "Uses", value: <Chips items={t.uses} /> });
  }
  if (t.changeCommand) {
    out.push({ name: "Change run", value: <Code>{t.changeCommand}</Code> });
  }
  if (t.paths?.length) {
    out.push({ name: "Checks", value: <Chips items={t.paths} /> });
  }
  if (t.results) {
    out.push({
      name: "Results",
      value: (
        <>
          <Meta>{t.results.format}</Meta>
          {t.results.path ? <Code>{t.results.path}</Code> : <Meta>from its output</Meta>}
        </>
      ),
    });
  }
  if (t.env?.passthrough?.length) {
    out.push({
      name: "Env",
      value: (
        <>
          <Chips items={t.env.passthrough} />
          <Meta>passed through</Meta>
        </>
      ),
    });
  }
  const set = Object.entries(t.env?.set ?? {}).map(([k, v]) => `${k}=${v}`);
  if (set.length) {
    out.push({
      name: t.env?.passthrough?.length ? "Env set" : "Env",
      value: (
        <>
          <Chips items={set} />
          <Meta>set</Meta>
        </>
      ),
    });
  }
  return out;
}

function AppUnderTest({ data, repo }: { data: RepoTests; repo: Repo }) {
  const app = data.app;
  return (
    <Group id="s-under" title={uiCopy.settingsPage.appTitle} note={uiCopy.settingsPage.appHelp(repo.name)}>
      {!app ? (
        <Row label="Not set" main={<Meta>{uiCopy.settingsPage.appStartsItself}</Meta>} />
      ) : (
        <>
          {app.build && <Row label="Build" main={<Code>{app.build}</Code>} />}
          <Row
            label="Start"
            main={
              <>
                <Code>{app.command}</Code>
                <Meta>{uiCopy.settingsPage.appPort(app.dir ? `in ${app.dir} · ` : "")}</Meta>
              </>
            }
          />
          <Row
            label="Ready"
            main={
              <>
                {app.readyPath ? <Code>{`GET ${app.readyPath}`}</Code> : <span>{uiCopy.settingsPage.portReady}</span>}
                <Meta>
                  {app.readyPath ? "below 400 " : ""}within {duration(app.readyTimeout)}
                </Meta>
              </>
            }
          />
          {app.env && <Row label="Env" main={<Chips items={Object.entries(app.env).map(([k, v]) => `${k}=${v}`)} />} />}
        </>
      )}
    </Group>
  );
}

function WorkspaceGroup({ data }: { data: RepoTests }) {
  const ws = data.workspace;
  return (
    <Group id="s-ws" title="Workspace">
      {!ws ? (
        <Row label="This machine" main={<Meta>{uiCopy.settingsPage.hostExecution}</Meta>} />
      ) : (
        <>
          <Row
            label="Image"
            main={
              <>
                <Code>{ws.image}</Code>
                <Meta>{uiCopy.settingsPage.containerExecution}</Meta>
              </>
            }
          />
          {ws.cache?.length ? (
            <Row
              label="Cache"
              main={
                <>
                  <Chips items={ws.cache} />
                  <Meta>{uiCopy.settingsPage.sharedWorkspace}</Meta>
                </>
              }
            />
          ) : null}
          {ws.include?.length ? (
            <Row
              label="Include"
              main={
                <>
                  <Chips items={ws.include} />
                  <Meta>{uiCopy.settingsPage.ignoredFiles}</Meta>
                </>
              }
            />
          ) : null}
          <Row
            label="Docker"
            main={<Meta>{ws.docker ? uiCopy.settingsPage.dockerAllowed : uiCopy.settingsPage.dockerDenied}</Meta>}
            end={<Meta>{ws.docker ? "On" : "Off"}</Meta>}
          />
        </>
      )}
    </Group>
  );
}

function ReportsGroup({ data, machine, repo }: { data: RepoTests; machine?: MachineSettings; repo: Repo }) {
  const [language, langFrom] = pick(data.report?.language, machine?.report?.language, "");
  const [format, formatFrom] = pick(data.report?.format, machine?.report?.format, "html");
  const [style, styleFrom] = pick(data.report?.style, undefined, "");
  const why = (s: Source) => (s === "machine" ? `${repo.name} does not set it, so this machine's choice applies.` : "");
  return (
    <Group id="s-report" title={uiCopy.settingsPage.reportsTitle}>
      <Row
        label="Language"
        main={
          <>
            {language ? <code className="set-chip">{language}</code> : <span>The agent's choice</span>}
            {why(langFrom) && <Meta>{why(langFrom)}</Meta>}
          </>
        }
        end={<SourceBadge source={langFrom} />}
      />
      <Row
        label="Format"
        main={
          <>
            <span>{formatLabels[format] ?? format}</span>
            {why(formatFrom) && <Meta>{why(formatFrom)}</Meta>}
          </>
        }
        end={<SourceBadge source={formatFrom} />}
      />
      <Row label="Style" main={style ? <Code>{style}</Code> : <span>No style file</span>} end={<SourceBadge source={styleFrom} />} />
    </Group>
  );
}

function DeliveryGroup({ data, machine }: { data: RepoTests; machine?: MachineSettings }) {
  const [how, from] = pick(data.delivery?.how, machine?.delivery?.how, "merge" as const);
  return (
    <Group id="s-delivery" title="Delivery">
      <Row
        label="Offer first"
        main={
          <>
            <span>{deliveryLabels[how]}</span>
            <Meta>{uiCopy.settingsPage.alternateDelivery}</Meta>
          </>
        }
        end={<SourceBadge source={from} />}
      />
    </Group>
  );
}

function LocalValues({ repo }: { repo: Repo }) {
  const { data, error } = useLocalValues(repo.id);
  return (
    <Group id="s-local" title={uiCopy.settingsPage.localValuesTitle} note={uiCopy.settingsPage.localValuesSource(repo.name)}>
      {error ? (
        <Row label="Error" main={<span className="t-meta tone-idle">{uiCopy.settingsPage.localValuesError(String(error))}</span>} />
      ) : !data ? (
        <Row label="Reading" main={<Meta>…</Meta>} />
      ) : data.length === 0 ? (
        <Row label="None" main={<Meta>{uiCopy.settingsPage.noLocalValues}</Meta>} />
      ) : (
        data.map((n) => <Named key={n} name={n} note={uiCopy.settingsPage.localValueScope} end={<Meta>Set</Meta>} />)
      )}
    </Group>
  );
}

// ---------- App tab ----------

function AppTab({ project, repos, signIn: SignIn }: { project: Project; repos: Repo[]; signIn: SignInGroup }) {
  return (
    <>
      <section aria-labelledby="scope-browser" className="set-scope">
        <h2 className="t-section" id="scope-browser">
          This browser
        </h2>
        <Appearance />
        <Layout />
        <PullRequests repos={repos} />
      </section>
      <section aria-labelledby="scope-agents" className="set-scope">
        <h2 className="t-section" id="scope-agents">
          Agents
        </h2>
        <SignIn group />
        <AgentSkills project={project} />
        <Limits />
      </section>
      <section aria-labelledby="scope-machine" className="set-scope">
        <h2 className="t-section" id="scope-machine">
          This machine
        </h2>
        <Machine />
      </section>
    </>
  );
}

const themeLabels: Record<ThemeChoice, string> = { system: "System", light: "Light", dark: "Dark" };

// Appearance is kept in this browser until the runtime stores app settings.
function Appearance() {
  const [scale, setScale] = useTextScale();
  const [theme, setTheme] = useTheme();
  return (
    <Group id="s-look" title="Appearance">
      <Row
        label="Theme"
        end={
          <SegmentedControl aria-label="Theme" size="sm" value={theme} onChange={(v) => setTheme(v as ThemeChoice)}>
            {THEMES.map((t) => (
              <SegmentedControl.Option key={t} value={t}>
                {themeLabels[t]}
              </SegmentedControl.Option>
            ))}
          </SegmentedControl>
        }
      />
      <Row
        label="Text size"
        main={<Meta>Default {scaleLabel(DEFAULT_TEXT_SCALE)}</Meta>}
        end={
          <SegmentedControl aria-label="Text size" size="sm" value={String(scale)} onChange={(v) => setScale(Number(v) as TextScale)}>
            {TEXT_SCALES.map((s) => (
              <SegmentedControl.Option key={s} value={String(s)}>
                {scaleLabel(s)}
              </SegmentedControl.Option>
            ))}
          </SegmentedControl>
        }
      />
    </Group>
  );
}

// Layout: the pane sizes people dragged, kept in this browser.
function Layout() {
  const [saved, setSaved] = useState(savedSplits);
  return (
    <Group id="s-layout" title="Layout">
      <Row
        label="Pane sizes"
        main={<Meta>{saved > 0 ? uiCopy.settingsPage.layoutHelp : uiCopy.settingsPage.defaultLayout}</Meta>}
        end={
          <Button
            color="secondary"
            variant="outline"
            size="sm"
            pill
            disabled={saved === 0}
            aria-label="Reset pane sizes"
            onClick={() => {
              resetSplits();
              setSaved(savedSplits());
            }}
          >
            Reset
          </Button>
        }
      />
    </Group>
  );
}

// PullRequests: where this browser said yes to pushing. Forgetting
// one makes its next pull request ask again.
function PullRequests({ repos }: { repos: Repo[] }) {
  const [list, setList] = useState(pushConsents);
  const nameOf = (path: string) => repos.find((r) => r.path === path)?.name ?? path.split("/").at(-1) ?? path;
  return (
    <Group id="s-push" title={uiCopy.settingsPage.pullRequestsTitle} note={uiCopy.settingsPage.pushConsent}>
      {list.length === 0 ? (
        <Row label="None" main={<Meta>{uiCopy.settingsPage.noPushes}</Meta>} />
      ) : (
        list.map((c) => (
          <Named
            key={`${c.repo}\n${c.remote}`}
            name={nameOf(c.repo)}
            note={`May push to ${c.remote}`}
            end={
              <Button
                color="secondary"
                variant="outline"
                size="sm"
                pill
                aria-label={`Forget pushing ${nameOf(c.repo)}`}
                onClick={() => {
                  forgetPush(c.repo, c.remote);
                  setList(pushConsents());
                }}
              >
                Forget
              </Button>
            }
          />
        ))
      )}
    </Group>
  );
}

// AgentSkills: whether each coding agent finds the entry skill, and the
// command that installs it for you where it does not. Redpact never writes
// the skill.
function AgentSkills({ project }: { project: Project }) {
  const { data } = useSkills(project.id);
  return (
    <Group id="s-skills" title="Skills" note={uiCopy.settingsPage.skillsHelp}>
      {data?.agents.map((a) => (
        <InstallRow key={a.target} agent={a} />
      ))}
    </Group>
  );
}

function InstallRow({ agent }: { agent: SkillAgent }) {
  const s = skillSummary(agent);
  const [copied, setCopied] = useState(false);
  const copy = (command: string) =>
    copyText(command).then(
      () => setCopied(true),
      () => setCopied(false),
    );
  return (
    <Row
      label={s.label}
      main={
        <>
          <span>{s.state}</span>
          {s.install && <Code>{s.install}</Code>}
          {s.repos && <Meta>{s.repos}</Meta>}
        </>
      }
      end={
        s.install && (
          <Button
            color="secondary"
            variant="ghost"
            size="sm"
            pill
            uniform
            aria-label={copied ? "Copied" : `Copy the ${s.label} install command`}
            onClick={() => void copy(s.install!)}
          >
            {copied ? <Check className="icon" aria-hidden="true" /> : <Copy className="icon" aria-hidden="true" />}
          </Button>
        )
      }
    />
  );
}

// Limits: what each agent Redpact starts may do. The runtime fixes them;
// no setting widens them, so the table only shows them.
function Limits() {
  const { data, loading, error } = useAgentLimits();
  return (
    <section aria-labelledby="s-limits">
      <div className="section-title set-title">
        <h3 className="t-body t-strong" id="s-limits">
          Limits
        </h3>
      </div>
      {data ? <LimitsTable limits={data} /> : <Status loading={loading} error={error} />}
    </section>
  );
}

function LimitsTable({ limits }: { limits: AgentLimits }) {
  return (
    <>
      <p className="t-meta set-note">{uiCopy.settingsPage.harnessLimits(limits.harness === "claude" ? "Claude Code" : limits.harness)}</p>
      <div className="card">
        <table className="ag-table" aria-label="Limits">
          <thead>
            <tr className="t-label">
              <th scope="col">Role</th>
              <th scope="col">Writes</th>
              <th scope="col">Commands and tools</th>
              <th scope="col">Network</th>
              <th scope="col">Time limit</th>
            </tr>
          </thead>
          <tbody>
            {limits.roles.map((r) => {
              const row = limitsRow(r, limits.timeoutMinutes);
              return (
                <tr key={r.role}>
                  <th scope="row">{r.role}</th>
                  <td>{row.writes}</td>
                  <td style={{ whiteSpace: "normal" }}>
                    {row.tools.map((t, i) => (
                      <Fragment key={t.text}>
                        {i > 0 && ", "}
                        {t.code ? <code>{t.text}</code> : t.text}
                      </Fragment>
                    ))}
                    {row.commits && "; Redpact commits"}
                  </td>
                  <td>{row.network}</td>
                  <td>{row.time}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <p className="t-meta card-note">
        {uiCopy.settingsPage.unreadablePaths(
          limits.unreadable.map((p, i) => (
            <Fragment key={p}>
              {i > 0 && ", "}
              <code>{p}</code>
            </Fragment>
          )),
          limits.dataFolderUnreadable && " and Redpact's data folder",
        )}
      </p>
    </>
  );
}

// VersionRow shows the running build and offers the newest published one.
// After an update the runtime restarts once its runs end; the page asks
// for its version until the new build answers, then reloads to run its UI.
function VersionRow() {
  const client = useClient();
  const update = useUpdate();
  const [asked, setAsked] = useState<string>();
  const [failed, setFailed] = useState<string>();
  const restartingOn = asked ?? (update.data?.updating ? update.data.latest : undefined);
  const health = useHealth(restartingOn ? 1000 : 0);
  const restarted = Boolean(restartingOn) && health.data?.version === restartingOn;
  useEffect(() => {
    if (restarted) {
      window.location.reload();
    }
  }, [restarted]);
  const u = update.data;
  let note: ReactNode = uiCopy.settingsPage.runtimeScope;
  if (u?.fromSource) {
    note = uiCopy.settingsPage.updateFromSource;
  } else if (restartingOn) {
    note = <span role="status">{uiCopy.settingsPage.updateRestarting(restartingOn)}</span>;
  } else if (u) {
    note = u.checkedAt ? uiCopy.settingsPage.updateChecked(new Date(u.checkedAt).toLocaleString()) : uiCopy.settingsPage.updateNotChecked;
  }
  const [checking, setChecking] = useState(false);
  async function check() {
    setFailed(undefined);
    setChecking(true);
    try {
      await client.checkUpdate();
      await update.refresh();
    } catch (err) {
      setFailed(String(err));
    } finally {
      setChecking(false);
    }
  }
  async function install() {
    setFailed(undefined);
    try {
      const v = await client.applyUpdate();
      if (v.updating && v.latest) {
        setAsked(v.latest);
      }
      await update.refresh();
    } catch (err) {
      setFailed(String(err));
    }
  }
  return (
    <Row
      label="Version"
      main={
        <>
          <Meta>{note}</Meta>
          {u?.available && u.latest && !restartingOn && (
            <a className="t-meta" href={`https://github.com/wo658/redpact/releases/tag/${u.latest}`} target="_blank" rel="noreferrer">
              {uiCopy.settingsPage.releaseNotes(u.latest)}
            </a>
          )}
          {failed && <span className="t-meta tone-idle">{failed}</span>}
        </>
      }
      end={
        <>
          <span className={health.error && !restartingOn ? "mono tone-idle" : "mono"}>
            {health.error && !restartingOn ? `Unreachable: ${health.error}` : (health.data?.version ?? "…")}
          </span>
          {u && !u.fromSource && !restartingOn && (
            <Button color="secondary" variant="soft" size="sm" pill disabled={checking} onClick={() => void check()}>
              {checking ? "Checking…" : "Check now"}
            </Button>
          )}
          {u?.available && u.latest && !restartingOn && (
            <Button color="primary" size="sm" pill onClick={() => void install()}>
              Update to {u.latest}
            </Button>
          )}
        </>
      }
    />
  );
}

// Machine: config.json in the data folder, for every repository here.
function Machine() {
  const { data, error } = useMachine();
  const env = useEnvironment();
  if (error) {
    return <p className="t-meta tone-idle">{uiCopy.settingsPage.configError(String(error))}</p>;
  }
  const [format, formatFrom] = pick(undefined, data?.report?.format, "html");
  const [how, howFrom] = pick(undefined, data?.delivery?.how, "merge" as const);
  return (
    <>
      <p className="t-meta set-note">{uiCopy.settingsPage.configSource}</p>
      <Group id="s-runtime" title="Runtime">
        <Row
          label="Port"
          main={
            <>
              <Code>{data ? `127.0.0.1:${data.port}` : "…"}</Code>
              {data && <Meta>{data.portFixed ? uiCopy.settingsPage.occupiedPort : `Takes a free port when ${data.port} is in use`}</Meta>}
            </>
          }
          end={data && <SourceBadge source={data.portFixed ? "machine" : "default"} />}
        />
        <Row
          label="Docker"
          main={
            <>
              {data?.dockerHost ? <Code>{data.dockerHost}</Code> : <span>{uiCopy.settingsPage.dockerLocation}</span>}
              <Meta>{data?.dockerHost ? uiCopy.settingsPage.dockerEngine : uiCopy.settingsPage.dockerLookup}</Meta>
            </>
          }
          end={data && <SourceBadge source={data.dockerHost ? "machine" : "default"} />}
        />
        <VersionRow />
      </Group>
      <Group id="s-secrets" title="Secrets" note={uiCopy.settingsPage.secretsHelp}>
        {!data || data.secrets.length === 0 ? (
          <Row label="None" main={<Meta>{uiCopy.settingsPage.noSecrets}</Meta>} />
        ) : (
          data.secrets.map((s) => <Named key={s} name={s} note={uiCopy.settingsPage.hiddenValue} end={<Meta>Set</Meta>} />)
        )}
      </Group>
      <Group id="s-defaults" title={uiCopy.settingsPage.defaultsTitle} note={uiCopy.settingsPage.defaultsHelp}>
        <Row
          label="Report"
          main={
            <span>
              {formatLabels[format] ?? format}
              {data?.report?.language ? ` · ${data.report.language}` : ""}
            </span>
          }
          end={<SourceBadge source={formatFrom} />}
        />
        <Row label="Delivery" main={<span>{deliveryLabels[how]}</span>} end={<SourceBadge source={howFrom} />} />
      </Group>
      <Group id="s-check" title={uiCopy.settingsPage.machineTitle}>
        <Row
          label="Tools"
          main={
            env.data ? (
              <span className={env.data.ok ? undefined : "tone-warn"}>
                {env.data.checks.map((c) => `${c.name} ${c.level === "ok" ? "found" : c.level}`).join(", ")}
              </span>
            ) : (
              <Meta>{env.error ? `Could not check: ${String(env.error)}` : "Checking…"}</Meta>
            )
          }
          end={
            <Button color="secondary" variant="outline" size="sm" pill onClick={env.refresh}>
              Check again
            </Button>
          }
        />
      </Group>
    </>
  );
}
