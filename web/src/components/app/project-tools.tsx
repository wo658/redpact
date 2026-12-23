import { toast } from "sonner";
import { InlineAlert } from "@/components/ui/alert";
import { PageToolbar } from "./page-toolbar";
import { useCallback, useEffect, useRef, useState } from "react";
import type { Checkout } from "@/api/generated/evidence";
import type { BaseApp, BaseChoice, Stack } from "@/api/generated/checkout";
import type { BaseAppOutput, LocalValue, LocalValueList } from "@/api/generated/api";
import type { Listing } from "@/api/generated/config";
import type { DiagramView } from "@/api/generated/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Spinner } from "@/components/ui/spinner";
import { Field, FieldLabel, FieldDescription } from "@/components/ui/field";
import { Tabs, TabsList, TabsTrigger, TabsContent } from "@/components/ui/tabs";
import { Select, SelectTrigger, SelectContent, SelectValue, SelectGroup, SelectItem } from "@/components/ui/select";
import type { Tree, Workspace } from "./navigation";
import { useResource, type Read, type Write } from "./resource";
import { AppRow, Services, Diagram, type AppRowProps, type BaseAppVerb } from "./catalog/infra";
import { SetupEditor } from "./setup-editor";
import { TestCommands } from "./catalog/settings";
import { MachineSettings } from "./machine-settings";
import { AgentSettings } from "./agent-settings";
import { TextSize } from "./text-size";

type ConnectProps = { write: Write; onConnected: (projectId: string) => void };
export function ConnectRepository({ write, onConnected, embedded = false }: ConnectProps & { embedded?: boolean }) {
  const [path, setPath] = useState("");
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState(false);
  const [connected, setConnected] = useState("");
  async function connect() {
    if (!path.trim() || pending) {
      return;
    }
    setPending(true);
    setFailure(false);
    setConnected("");
    try {
      const checkout = (await write("checkouts", { dir: path.trim() })) as Checkout;
      if (!checkout?.id || !checkout.projectId) {
        throw new Error("Missing checkout");
      }
      setConnected(path.trim());
      setPath("");
      onConnected(checkout.projectId);
    } catch {
      setFailure(true);
    } finally {
      setPending(false);
    }
  }
  return (
    <form
      className={embedded ? "flex flex-col gap-3 py-3 text-sm" : "mx-auto flex max-w-lg flex-col gap-4 px-6 py-12 text-sm"}
      onSubmit={(e) => {
        e.preventDefault();
        void connect();
      }}
    >
      {!embedded && <h2 className="text-xl font-semibold">No projects yet</h2>}
      <Field data-invalid={failure}>
        <FieldLabel htmlFor={embedded ? "settings-path" : "start-path"}>Repository path</FieldLabel>
        <Input
          id={embedded ? "settings-path" : "start-path"}
          autoComplete="off"
          value={path}
          disabled={pending}
          aria-invalid={failure}
          placeholder="~/projects/redpact"
          onChange={(e) => {
            setPath(e.target.value);
            setFailure(false);
            setConnected("");
          }}
        />
        <FieldDescription>Enter a folder inside a local Git repository.</FieldDescription>
      </Field>
      {failure && <InlineAlert>Couldn’t connect this repository. Check the folder path and Git installation.</InlineAlert>}
      {connected && <InlineAlert success>Connected {connected}</InlineAlert>}
      <Button type="submit" className="self-end" disabled={!path.trim() || pending}>
        {pending && <Spinner />}
        {pending ? "Connecting…" : "Add repository"}
      </Button>
    </form>
  );
}

// firstRead is true until a resource answers for the first time. Later reads
// keep what is on screen, an alert and its button included.
function firstRead(resource: { loading: boolean; data?: unknown; failed?: boolean }) {
  return resource.loading && resource.data === undefined && !resource.failed;
}

type ProjectProps = { project?: Workspace; read: Read };
export function Infrastructure({ project, read, write, revision = 0 }: ProjectProps & { write?: Write; revision?: number }) {
  const [retry, setRetry] = useState(0);
  const [view, setView] = useState("services");
  const prefix = project ? "projects/" + encodeURIComponent(project.id) : "";
  const stack = useResource<Stack>(read, prefix && prefix + "/stack", revision + retry);
  const diagramRead = useCallback(
    async (path: string, signal: AbortSignal) => {
      try {
        return await read(path, signal);
      } catch (error) {
        if (error instanceof Error && "status" in error && error.status === 404) {
          return null;
        }
        throw error;
      }
    },
    [read],
  );
  const diagram = useResource<DiagramView | null>(diagramRead, prefix && view === "diagram" ? prefix + "/diagram" : "", revision + retry);
  if (!project) {
    return <p>No project selected</p>;
  }
  const refresh = (
    <Button variant="outline" size="sm" onClick={() => setRetry((n) => n + 1)}>
      Check again
    </Button>
  );
  return (
    <Tabs value={view} onValueChange={setView} className="h-full min-h-0 gap-0">
      <PageToolbar>
        <TabsList aria-label="Infrastructure">
          <TabsTrigger value="services">Services</TabsTrigger>
          <TabsTrigger value="diagram">Diagram</TabsTrigger>
        </TabsList>
      </PageToolbar>
      <TabsContent value="services" className="min-h-0 overflow-auto">
        {firstRead(stack) ? (
          <Spinner aria-label="Loading services" />
        ) : !stack.data?.services ? (
          <InlineAlert>Couldn’t load services. {refresh}</InlineAlert>
        ) : (
          <Services
            services={stack.data.services}
            renderApp={(row) => {
              const { name, repoId } = row.service;
              // A repository has one base app, and its first entry holds it.
              const owner = stack.data?.services.find((service) => service.kind === "app" && service.repoId === repoId)?.name;
              const known = project.repos.some((repo) => repo.id === repoId && repo.known);
              const note = !repoId ? "Base app unavailable" : !known ? "Not connected" : owner !== name ? "Same base app as " + owner : "";
              return repoId && !note ? (
                <BaseAppRow key={name} {...row} repoId={repoId} read={read} write={write} revision={revision + retry} />
              ) : (
                <AppRow key={name} {...row} note={note} />
              );
            }}
          />
        )}
      </TabsContent>
      <TabsContent value="diagram" className="min-h-0 overflow-auto">
        {firstRead(diagram) ? (
          <Spinner aria-label="Loading diagram" />
        ) : diagram.failed && diagram.data === undefined ? (
          <InlineAlert>Couldn’t load diagram. {refresh}</InlineAlert>
        ) : (
          <Diagram url={diagram.data?.url} />
        )}
      </TabsContent>
    </Tabs>
  );
}

/** BaseAppRow reads, starts and stops the base branch app of an app's repository. */
function BaseAppRow({
  repoId,
  read,
  write,
  revision,
  ...row
}: AppRowProps & { repoId: string; read: Read; write?: Write; revision: number }) {
  const [asked, setAsked] = useState(0);
  const [pending, setPending] = useState<BaseAppVerb>();
  const [answer, setAnswer] = useState<{ app: BaseApp; over?: BaseAppOutput }>();
  const [refused, setRefused] = useState<{ verb: BaseAppVerb; at: string }>();
  const path = "repos/" + encodeURIComponent(repoId) + "/baseApp";
  const loaded = useResource<BaseAppOutput>(read, path, revision + asked);
  const latest = useRef(loaded.data);
  useEffect(() => {
    latest.current = loaded.data;
  });
  // The last answer stays while the runtime restarts.
  if (!loaded.data) {
    return <AppRow {...row} note={loaded.failed ? "Couldn’t read the base app." : "Checking…"} />;
  }
  // An action's answer is newer than the read it replaces, until the next
  // read lands.
  const app = (answer?.over === loaded.data ? answer.app : loaded.data.app) ?? { repoId, repo: "", state: "stopped" as const };
  const at = app.state + "/" + (app.update?.state ?? "");
  if (refused && refused.at !== at) {
    // Forgotten rather than hidden, so it stays away when the app comes
    // back to the state it was refused in.
    setRefused(undefined);
  }
  async function act(verb: BaseAppVerb) {
    if (!write) {
      return;
    }
    setPending(verb);
    setRefused(undefined);
    try {
      // Starting again is how a failed commit is tried again.
      const output = (await write(path + (verb === "stop" ? ":stop" : ":start"), {})) as BaseAppOutput;
      if (output.app) {
        setAnswer({ app: output.app, over: latest.current });
      }
    } catch {
      setRefused({ verb, at });
    } finally {
      setPending(undefined);
      setAsked((n) => n + 1);
    }
  }
  return <AppRow {...row} app={app} pending={pending} refused={refused?.verb} onAct={write && ((verb) => void act(verb))} />;
}

// automatic is the picker's value for the base Redpact infers.
const automatic = "\u0000automatic";

// BaseBranch picks the repository's base branch for this machine, or
// leaves it to Redpact. A picked branch that is gone stays shown as it is:
// the runtime never swaps it for a guess.
function BaseBranch({ repoId, name, read, write }: { repoId: string; name: string; read: Read; write?: Write }) {
  const path = "repos/" + encodeURIComponent(repoId) + "/base";
  const loaded = useResource<BaseChoice>(read, path, 0);
  const [changed, setChanged] = useState<BaseChoice>();
  const [pending, setPending] = useState(false);
  const choice = changed ?? loaded.data;
  if (loaded.loading) {
    return <Spinner aria-label={"Loading the base branch of " + name} />;
  }
  if (!choice) {
    return <span className="text-muted-foreground">Base branch unavailable</span>;
  }
  const gone = choice.chosen && !choice.branches.includes(choice.base);
  async function pick(value: string) {
    if (!write || pending) {
      return;
    }
    setPending(true);
    try {
      setChanged((await (value === automatic ? write(path) : write(path, { branch: value }))) as BaseChoice);
    } catch {
      toast.error("Couldn’t change the base branch");
    } finally {
      setPending(false);
    }
  }
  const inferred = choice.chosen ? "" : choice.base;
  return (
    <Select value={choice.chosen ? choice.base : automatic} onValueChange={pick} disabled={!write || pending}>
      <SelectTrigger size="sm" aria-label={"Base branch of " + name} className="max-w-56">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectGroup>
          <SelectItem value={automatic}>{inferred ? "Automatic (" + inferred + ")" : "Automatic"}</SelectItem>
          {gone && <SelectItem value={choice.base}>{choice.base + " (missing)"}</SelectItem>}
          {choice.branches.map((branch) => (
            <SelectItem key={branch} value={branch}>
              {branch}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  );
}

function SectionTab({ value, children }: { value: string; children: string }) {
  return (
    <TabsTrigger
      value={value}
      className="h-8 flex-none px-2 max-sm:group-data-vertical/tabs:w-auto dark:data-active:text-foreground after:hidden hover:bg-foreground/5 group-data-[variant=line]/tabs-list:data-active:bg-foreground/8 dark:group-data-[variant=line]/tabs-list:data-active:bg-foreground/8"
    >
      {children}
    </TabsTrigger>
  );
}

export function ProjectSettings({
  project,
  read,
  dark,
  onDark,
  trees = [],
  write,
  onConnected,
  initialSection = "general",
}: ProjectProps & Partial<ConnectProps> & { dark: boolean; onDark: (value: boolean) => void; trees?: Tree[]; initialSection?: string }) {
  const [selected, pick] = useState("");
  const [revision, refresh] = useState(0);
  const [section, setSection] = useState(initialSection);
  const repos = project?.repos.filter((repo) => repo.known) ?? [];
  const repo = repos.find((r) => r.id === selected) ?? repos[0];
  const prefix = repo && section !== "general" ? "repos/" + encodeURIComponent(repo.id) : "";
  const listing = useResource<Listing>(read, prefix && prefix + "/tests", revision);
  const local = useResource<LocalValueList>(read, prefix && section === "environment" ? prefix + "/localValues" : "", revision);
  // A change answers with the new list, which stands until the next read.
  const [changed, setChanged] = useState<{ list: LocalValueList; over?: LocalValueList; count: number }>();
  const config = listing.data;
  const change = changed && changed.over === local.data ? changed : undefined;
  const values = change?.list ?? local.data;
  const onList = (list: LocalValueList) => setChanged((last) => ({ list, over: local.data, count: (last?.count ?? 0) + 1 }));
  const checkoutTrees = trees.filter((t) => t.repoId === repo?.id);
  return (
    <Tabs
      orientation="vertical"
      value={section}
      onValueChange={setSection}
      className="h-full min-h-0 min-w-0 flex-col gap-0 text-sm sm:flex-row"
    >
      <TabsList
        aria-label="Settings"
        variant="line"
        className="w-full shrink-0 justify-start overflow-x-auto border-b p-2 max-sm:group-data-vertical/tabs:flex-row sm:w-44 sm:self-stretch sm:group-data-vertical/tabs:h-auto sm:border-r sm:border-b-0"
      >
        <SectionTab value="general">General</SectionTab>
        <SectionTab value="machine">Machine</SectionTab>
        <SectionTab value="agents">Agents</SectionTab>
        {repo && (
          <>
            <SectionTab value="tests">Tests</SectionTab>
            <SectionTab value="environment">Environment</SectionTab>
          </>
        )}
      </TabsList>
      {/* A new section starts at its top. */}
      <div key={section} className="min-h-0 min-w-0 flex-1 overflow-y-auto px-5 py-2">
        <TabsContent value="general" className="divide-y">
          <Field orientation="horizontal" className="py-4">
            <FieldLabel htmlFor="appearance">Dark mode</FieldLabel>
            <Switch id="appearance" checked={dark} onCheckedChange={onDark} />
          </Field>
          <TextSize />
          {project && (
            <div className="py-4">
              <h3 className="mb-2 font-medium">{project.name}</h3>
              {project.repos.map((item) => (
                <div key={item.id} className="flex flex-wrap items-center justify-between gap-2 py-1 text-sm">
                  <span className="break-all">{item.name}</span>
                  {item.known ? (
                    <BaseBranch repoId={item.id} name={item.name} read={read} write={write} />
                  ) : (
                    <span className="text-muted-foreground">Not connected</span>
                  )}
                </div>
              ))}
              {project.repos.some((item) => item.known) && (
                <FieldDescription className="mt-2">
                  The base branch is what work merges into and what failures are compared with. It is kept on this machine only.
                </FieldDescription>
              )}
            </div>
          )}
          {write && onConnected && <ConnectRepository embedded write={write} onConnected={onConnected} />}
        </TabsContent>
        <TabsContent value="machine" className="py-3">
          {section === "machine" && <MachineSettings read={read} write={write} />}
        </TabsContent>
        <TabsContent value="agents" className="py-3">
          {section === "agents" && <AgentSettings read={read} write={write} projectId={project?.id} />}
        </TabsContent>
        {(section === "tests" || section === "environment") && repo && (
          <div className="flex flex-wrap items-center gap-3 pt-3">
            <Select value={repo.id} onValueChange={pick}>
              <SelectTrigger aria-label="Repository">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  {repos.map((r) => (
                    <SelectItem key={r.id} value={r.id}>
                      {r.name}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
            <Button size="sm" variant="ghost" onClick={() => refresh((n) => n + 1)}>
              Refresh
            </Button>
          </div>
        )}
        {prefix && listing.loading && <Spinner aria-label="Loading settings" />}
        {prefix && listing.failed && <InlineAlert>Couldn’t load repository settings.</InlineAlert>}
        <TabsContent value="tests">
          {config && (
            <>
              {config.found && !config.valid && <InlineAlert>Invalid settings</InlineAlert>}
              <TestCommands tests={config.tests ?? []} />
              {write && checkoutTrees.length > 0 && (
                <SetupEditor key={repo?.id} trees={checkoutTrees} read={read} write={write} onApplied={() => refresh((n) => n + 1)} />
              )}
            </>
          )}
        </TabsContent>
        <TabsContent value="environment" className="flex flex-col gap-3 py-3">
          {config && (
            <>
              <h3 className="font-medium">Workspace</h3>
              <code className="text-xs break-all">{config.workspace?.image ?? "This machine"}</code>
            </>
          )}
          <h3 className="font-medium">Local values</h3>
          {local.loading && !local.data ? (
            <Spinner aria-label="Loading local values" />
          ) : local.failed && !local.data ? (
            <InlineAlert>Couldn’t load local values.</InlineAlert>
          ) : repo && values?.names.length ? (
            // Another repository or a change starts the rows over, hidden.
            <ul key={repo.id + "/" + (change?.count ?? 0)} className="flex flex-col gap-1">
              {values.names.map((name) => (
                <LocalValueRow
                  key={name}
                  repoId={repo.id}
                  name={name}
                  hint={values.hints[name]}
                  read={read}
                  write={write}
                  onList={onList}
                />
              ))}
            </ul>
          ) : (
            <p className="text-muted-foreground">No local values</p>
          )}
          {write && repo && <LocalValueForm key={repo.id} write={write} repoId={repo.id} onList={onList} />}
        </TabsContent>
      </div>
    </Tabs>
  );
}

function localValuePath(repoId: string, name: string) {
  return "repos/" + encodeURIComponent(repoId) + "/localValues/" + encodeURIComponent(name);
}

// LocalValueRow keeps its value hidden, and out of the page, until a person
// asks to show it. Copying does not show it.
function LocalValueRow({
  repoId,
  name,
  hint = "",
  read,
  write,
  onList,
}: {
  repoId: string;
  name: string;
  hint?: string;
  read: Read;
  write?: Write;
  onList: (list: LocalValueList) => void;
}) {
  const [shown, setShown] = useState<string>();
  const [pending, setPending] = useState(false);
  const path = localValuePath(repoId, name);
  async function load() {
    return ((await read(path, new AbortController().signal)) as LocalValue).value;
  }
  async function show() {
    setPending(true);
    try {
      setShown(await load());
    } catch {
      toast.error("Couldn’t read " + name);
    } finally {
      setPending(false);
    }
  }
  async function copy() {
    try {
      // The browser allows a copy only while it handles the click, so it
      // gets the value as a promise rather than after the read.
      const text = load().then((value) => new Blob([value], { type: "text/plain" }));
      await navigator.clipboard.write([new ClipboardItem({ "text/plain": text })]);
      toast.success(name + " copied");
    } catch {
      toast.error("Couldn’t copy " + name);
    }
  }
  return (
    <li className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 sm:grid-cols-[minmax(0,2fr)_minmax(0,3fr)_auto]">
      <span className="font-mono text-xs break-all max-sm:col-span-2">{name}</span>
      <span className="font-mono text-xs break-all whitespace-pre-wrap text-muted-foreground">{shown ?? "••••••••" + hint}</span>
      <span className="flex">
        <Button
          size="sm"
          variant="ghost"
          className="w-14"
          aria-label={(shown === undefined ? "Show " : "Hide ") + name}
          disabled={pending}
          onClick={() => (shown === undefined ? void show() : setShown(undefined))}
        >
          {shown === undefined ? "Show" : "Hide"}
        </Button>
        <Button size="sm" variant="ghost" aria-label={"Copy " + name} onClick={() => void copy()}>
          Copy
        </Button>
        {write && (
          <Button
            size="sm"
            variant="ghost"
            aria-label={"Remove " + name}
            onClick={() =>
              void write(path).then(
                (list) => onList(list as LocalValueList),
                () => toast.error("Couldn’t remove " + name),
              )
            }
          >
            Remove
          </Button>
        )}
      </span>
    </li>
  );
}

function LocalValueForm({ write, repoId, onList }: { write: Write; repoId: string; onList: (list: LocalValueList) => void }) {
  const [name, setName] = useState("");
  const [value, setValue] = useState("");
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);
  return (
    <form
      aria-label="Set a local value"
      className="flex flex-col gap-2 border-t pt-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (!name.trim() || !value || pending) {
          return;
        }
        setPending(true);
        setFailed(false);
        write(localValuePath(repoId, name.trim()), { value }, "PATCH").then(
          (list) => {
            setName("");
            setValue("");
            setPending(false);
            onList(list as LocalValueList);
          },
          () => {
            setFailed(true);
            setPending(false);
          },
        );
      }}
    >
      <div className="grid gap-2 sm:grid-cols-2">
        <Field>
          <FieldLabel htmlFor="local-name">Name</FieldLabel>
          <Input id="local-name" className="font-mono" autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <Field>
          <FieldLabel htmlFor="local-value">Value</FieldLabel>
          <Input id="local-value" type="password" autoComplete="off" value={value} onChange={(e) => setValue(e.target.value)} />
        </Field>
      </div>
      <FieldDescription>Values stay on this machine. They are hidden until you show them.</FieldDescription>
      {failed && <InlineAlert>Couldn’t set this value.</InlineAlert>}
      <Button size="sm" type="submit" className="self-start" disabled={pending || !name.trim() || !value}>
        Set value
      </Button>
    </form>
  );
}
