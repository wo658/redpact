import { useState } from "react";
import type { View } from "@/api/generated/setup";
import type { Environment } from "@/api/generated/setup";
import type { MachineListing } from "@/api/generated/config";
import { InlineAlert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/ui/spinner";
import { errorCode, useResource, type Read, type Write } from "./resource";

// MachineSettings is what holds for every project on this machine: the
// Redpact build and its updates, what `redpact doctor` checks and
// config.json, whose secrets are named and never shown.
export function MachineSettings({ read, write }: { read: Read; write?: Write }) {
  return (
    <div className="flex flex-col divide-y">
      <RuntimeUpdate read={read} write={write} />
      <MachineCheck read={read} />
      <MachineConfig read={read} />
    </div>
  );
}

function RuntimeUpdate({ read, write }: { read: Read; write?: Write }) {
  const loaded = useResource<View>(read, "runtime/update", 0);
  const [changed, setChanged] = useState<View>();
  const [pending, setPending] = useState(false);
  const [problem, setProblem] = useState("");
  const view = changed ?? loaded.data;
  async function ask(path: string) {
    if (!write || pending) {
      return;
    }
    setPending(true);
    setProblem("");
    try {
      setChanged((await write(path, {})) as View);
    } catch (error) {
      const code = errorCode(error);
      setProblem(
        code === "updating"
          ? "An update is already being installed."
          : path === "runtime:update"
            ? "Couldn’t install the update."
            : "Couldn’t check for updates.",
      );
    } finally {
      setPending(false);
    }
  }
  return (
    <section aria-label="Redpact" className="flex flex-col gap-2 pb-4">
      <h3 className="font-medium">Redpact</h3>
      {loaded.loading && !view ? (
        <Spinner aria-label="Loading the Redpact version" />
      ) : !view ? (
        <InlineAlert>Couldn’t read the Redpact version.</InlineAlert>
      ) : (
        <>
          <Row name="Version">
            <span className="font-mono">{view.current}</span>
          </Row>
          {view.fromSource ? (
            <p className="text-muted-foreground">This Redpact was built from source; it is updated by building it again.</p>
          ) : view.updating ? (
            <p role="status">
              Installed {view.latest}. Redpact restarts on {view.latest} once its runs end.
            </p>
          ) : (
            <>
              <Row name="Latest">{view.available ? view.latest + " available" : "Up to date"}</Row>
              {view.checkedAt && (
                <Row name="Checked">
                  <time dateTime={view.checkedAt}>{new Date(view.checkedAt).toLocaleString()}</time>
                </Row>
              )}
              {write && (
                <div className="flex flex-wrap gap-2 pt-1">
                  <Button size="sm" variant="outline" disabled={pending} onClick={() => void ask("runtime/update:check")}>
                    Check for updates
                  </Button>
                  {view.available && view.latest && (
                    <Button size="sm" disabled={pending} onClick={() => void ask("runtime:update")}>
                      Install {view.latest}
                    </Button>
                  )}
                </div>
              )}
            </>
          )}
          {problem && <InlineAlert>{problem}</InlineAlert>}
        </>
      )}
    </section>
  );
}

const levels = { ok: "OK", warning: "Warning", error: "Error" } as const;

function MachineCheck({ read }: { read: Read }) {
  const [fresh, setFresh] = useState(0);
  // A fresh check runs every tool again; the plain answer may be cached.
  const state = useResource<Environment>(read, fresh ? "environment?fresh=true" : "environment", fresh);
  const env = state.data;
  return (
    <section aria-label="This machine" className="flex flex-col gap-2 py-4">
      <div className="flex items-center justify-between gap-2">
        <h3 className="font-medium">This machine</h3>
        <Button size="sm" variant="ghost" disabled={state.loading} onClick={() => setFresh((n) => n + 1)}>
          Check again
        </Button>
      </div>
      {state.loading && !env ? (
        <Spinner aria-label="Checking this machine" />
      ) : !env ? (
        <InlineAlert>Couldn’t check this machine.</InlineAlert>
      ) : (
        <>
          <Row name="Runtime">
            {env.runtime.version} · {env.runtime.os}/{env.runtime.arch}
          </Row>
          <Row name="Docker">{env.docker.reachable ? env.docker.addr || "Reachable" : env.docker.reason || "Not reachable"}</Row>
          {!env.docker.reachable && env.docker.fix && <code className="block text-xs break-all">{env.docker.fix}</code>}
          <ul className="flex flex-col gap-1.5">
            {env.checks.map((check) => (
              <li key={check.kind + check.name} className="flex flex-col gap-0.5">
                <div className="flex flex-wrap justify-between gap-2">
                  <span className="font-mono text-xs">{check.name}</span>
                  <span className={check.level === "ok" ? "text-muted-foreground" : check.level === "error" ? "text-destructive" : ""}>
                    {[levels[check.level], check.version].filter(Boolean).join(" · ")}
                  </span>
                </div>
                {check.detail && <p className="text-xs text-muted-foreground">{check.detail}</p>}
                {check.level !== "ok" && check.install && <code className="text-xs break-all">{check.install}</code>}
              </li>
            ))}
          </ul>
          {env.unset.length > 0 && (
            <>
              <h4 className="pt-2 text-xs font-medium text-muted-foreground">Repositories without settings</h4>
              <ul>
                {env.unset.map((repo) => (
                  <li key={repo.repoId} className="text-xs break-all">
                    {repo.name} <span className="text-muted-foreground">{repo.path}</span>
                  </li>
                ))}
              </ul>
            </>
          )}
        </>
      )}
    </section>
  );
}

function MachineConfig({ read }: { read: Read }) {
  const state = useResource<MachineListing>(read, "machineSettings", 0);
  const config = state.data;
  return (
    <section aria-label="Machine settings" className="flex flex-col gap-2 pt-4">
      <h3 className="font-medium">Machine settings</h3>
      {state.loading ? (
        <Spinner aria-label="Loading machine settings" />
      ) : !config ? (
        <InlineAlert>Couldn’t read this machine’s config.json.</InlineAlert>
      ) : (
        <>
          <Row name="Port">
            <span>{config.port}</span>
            {!config.portFixed && <span className="text-muted-foreground"> · default</span>}
          </Row>
          {config.dockerHost && (
            <Row name="Docker host">
              <span className="font-mono text-xs break-all">{config.dockerHost}</span>
            </Row>
          )}
          <Row name="Report language">{config.report?.language || "Not set"}</Row>
          <Row name="Report format">{config.report?.format || "Not set"}</Row>
          {config.report?.style && (
            <Row name="Report style">
              <span className="font-mono text-xs break-all">{config.report.style}</span>
            </Row>
          )}
          <Row name="Offer first">{config.delivery?.how === "pr" ? "Pull request" : "Merge"}</Row>
          <Row name="Resolved conflicts">{config.delivery?.conflicts === "review" ? "Review first" : "Merge"}</Row>
          {config.agent?.cli && <Row name="Agent CLI">{config.agent.cli}</Row>}
          <h4 className="pt-2 text-xs font-medium text-muted-foreground">Secrets</h4>
          {config.secrets.length ? (
            <ul>
              {config.secrets.map((name) => (
                <li key={name} className="font-mono text-xs break-all">
                  {name}
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-muted-foreground">No secrets</p>
          )}
        </>
      )}
    </section>
  );
}

export function Row({ name, children }: { name: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-wrap justify-between gap-2">
      <span className="text-muted-foreground">{name}</span>
      <span className="min-w-0 text-right">{children}</span>
    </div>
  );
}
