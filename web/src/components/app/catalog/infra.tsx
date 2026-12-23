import { useLayoutEffect, useRef, type ReactNode } from "react";
import type { BaseApp } from "@/api/generated/checkout";
import { AppWindow, Cloud, Container, Database, ExternalLink, SquareTerminal } from "lucide-react";
import { Alert, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Empty, EmptyHeader, EmptyTitle, EmptyDescription } from "@/components/ui/empty";
import { Spinner } from "@/components/ui/spinner";
import { localUrl } from "@/lib/local-url";
import { definition, usedBy, type Service } from "@/model/services";

export type AppRowProps = { service: Service; users: string[]; dockerDown: boolean };

/**
 * Services lists a project's apps, which a person runs from here, and then
 * the services those apps use, which only tests and apps start.
 */
export function Services({ services, renderApp }: { services: Service[]; renderApp: (row: AppRowProps) => ReactNode }) {
  if (!services.length) {
    return (
      <Empty>
        <EmptyHeader>
          <EmptyTitle>No services</EmptyTitle>
          <EmptyDescription>This project has no service definitions.</EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  }
  const users = usedBy(services);
  const dockerDown = services.some((service) => service.state === "down");
  const apps = services.filter((service) => service.kind === "app");
  const others = services.filter((service) => service.kind !== "app");
  const titled = apps.length > 0 && others.length > 0;
  return (
    <div className="max-w-4xl p-5 text-sm">
      {/* Rows follow the column, not the window: the sidebar and a half-width window narrow it. */}
      <div className="@container flex flex-col gap-6">
        {dockerDown && (
          <Alert>
            <AlertTitle>Docker is not reachable</AlertTitle>
          </Alert>
        )}
        {apps.length > 0 && (
          <Group title={titled ? "Apps" : undefined}>
            {apps.map((service) => renderApp({ service, users: users[service.name] ?? [], dockerDown }))}
          </Group>
        )}
        {others.length > 0 && (
          <Group title={titled ? "Other services" : undefined}>
            {others.map((service) => (
              <OtherRow key={service.name} service={service} users={users[service.name] ?? []} />
            ))}
          </Group>
        )}
      </div>
    </div>
  );
}

function Group({ title, children }: { title?: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-2">
      {title && <h2 className="font-medium">{title}</h2>}
      <ul className="divide-y rounded-lg border bg-card">{children}</ul>
    </section>
  );
}

function ServiceName({ children }: { children: string }) {
  return (
    <span data-slot="service-name" className="min-w-0 font-medium wrap-anywhere">
      {children}
    </span>
  );
}

function OtherRow({ service, users }: { service: Service; users: string[] }) {
  const Icon =
    service.kind === "external"
      ? Cloud
      : service.kind === "compose"
        ? Container
        : service.provider === "process"
          ? SquareTerminal
          : Database;
  return (
    <li className="grid grid-cols-[1rem_minmax(0,1fr)] gap-x-3 px-4 py-2.5">
      <Icon aria-hidden="true" className="mt-0.5 size-4 text-muted-foreground" />
      <div className="grid gap-x-4 @lg:grid-cols-[9rem_minmax(0,1fr)_minmax(0,1fr)]">
        <ServiceName>{service.name}</ServiceName>
        <span className="font-mono text-xs leading-5 wrap-anywhere text-muted-foreground">{definition(service)}</span>
        {users.length > 0 && (
          <span className="text-xs leading-5 wrap-anywhere text-muted-foreground @lg:text-right">Used by {users.join(", ")}</span>
        )}
      </div>
    </li>
  );
}

const baseAppStates = { starting: "Starting", running: "Running", failed: "Failed", stopped: "Stopped" };
const dots = { running: "bg-success", failed: "bg-destructive", stopped: "border border-muted-foreground" };
const refusals = {
  start: "Couldn’t start the base app.",
  stop: "Couldn’t stop the base app.",
  retry: "Couldn’t try again.",
};
export type BaseAppVerb = keyof typeof refusals;

/** baseAppFailure is what failed last: the app itself, or a newer commit while the app keeps running. */
export function baseAppFailure(app?: BaseApp) {
  if (app?.state === "failed") {
    return { title: "", commit: app.commit, detail: app.detail };
  }
  if (app?.update?.state === "failed") {
    const { commit, detail } = app.update;
    return { title: commit ? commit.slice(0, 7) + " failed" : "Update failed", commit, detail };
  }
  return undefined;
}

/**
 * AppRow is an app and its repository's base branch app. It shows note in
 * place of a state when this row has no base app of its own to run.
 */
export function AppRow({
  service,
  users,
  dockerDown,
  note,
  app,
  pending,
  refused,
  onAct,
}: AppRowProps & {
  note?: string;
  app?: BaseApp;
  pending?: BaseAppVerb;
  refused?: BaseAppVerb;
  /** onAct is absent where the base app can only be looked at. */
  onAct?: (verb: BaseAppVerb) => void;
}) {
  const row = useRef<HTMLLIElement>(null);
  const retried = useRef(false);
  const state = app?.state;
  const failure = baseAppFailure(app);
  const failed = !!failure;
  // Try again leaves with the failure, and the browser then drops its focus
  // to the page. Focus that went elsewhere meanwhile stays there.
  useLayoutEffect(() => {
    if (failed || !retried.current) {
      return;
    }
    retried.current = false;
    if (document.activeElement === document.body) {
      row.current?.focus();
    }
  }, [failed]);

  function button(verb: BaseAppVerb, label: string, name: string) {
    return (
      onAct && (
        <Button
          size="sm"
          variant="outline"
          className="aria-disabled:opacity-50"
          aria-label={name}
          // Unlike disabled, this keeps the keyboard on the button.
          aria-disabled={!!pending}
          onClick={() => {
            if (!pending) {
              retried.current = verb === "retry";
              onAct(verb);
            }
          }}
        >
          {pending === verb && <Spinner aria-hidden="true" />}
          {label}
        </Button>
      )
    );
  }
  const retry = failure && button("retry", "Try again", "Try again for " + service.name);
  const relations = [
    service.repo && "Repository " + service.repo,
    service.uses?.length && "Uses " + service.uses.map((use) => use.replace(/=(.*)$/, " ($1)")).join(", "),
    users.length && "Used by " + users.join(", "),
    service.source?.startsWith("pin:") && "Other repositories use " + service.source.slice("pin:".length),
  ].filter(Boolean);
  return (
    <li ref={row} tabIndex={-1} className="grid grid-cols-[1rem_minmax(0,1fr)] gap-x-3 px-4 py-3">
      <AppWindow aria-hidden="true" className="mt-1.5 size-4 text-muted-foreground" />
      <div className="flex min-w-0 flex-col gap-1">
        <div className="flex flex-wrap items-start gap-x-4 gap-y-1 @3xl:grid @3xl:grid-cols-[9rem_9rem_minmax(0,1fr)_auto]">
          <span className="min-w-0 py-1">
            <ServiceName>{service.name}</ServiceName>
          </span>
          <span className={"flex items-center gap-2 py-1" + (state ? "" : " text-muted-foreground @3xl:col-span-2")}>
            {state === "starting" && <Spinner aria-hidden="true" className="size-3" />}
            {state && state !== "starting" && (
              <span
                aria-hidden="true"
                className={"size-2 shrink-0 rounded-full " + (state === "running" && dockerDown ? "bg-muted-foreground" : dots[state])}
              />
            )}
            {state ? (
              // The runtime cannot see a container while Docker is away.
              <span>{state === "running" && dockerDown ? "Last seen running" : baseAppStates[state]}</span>
            ) : (
              note
            )}
          </span>
          {state && (
            <span className="flex min-w-0 flex-wrap gap-x-4 @max-3xl:order-last @max-3xl:w-full @3xl:py-1">
              {state === "running" && app?.url && (
                <a
                  href={localUrl(app.url)}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 font-mono text-xs leading-5 break-all underline-offset-2 hover:underline"
                >
                  {app.url}
                  <ExternalLink aria-hidden="true" className="size-3 shrink-0" />
                </a>
              )}
              {state !== "stopped" && app?.commit && (
                <span className="wrap-anywhere text-muted-foreground">
                  {(app.branch ? app.branch + " at " : "") + app.commit.slice(0, 7)}
                </span>
              )}
            </span>
          )}
          {state && (
            <span className="ml-auto flex flex-wrap justify-end gap-2">
              {state === "failed" && retry}
              {state === "stopped"
                ? button("start", "Start base app", "Start base app of " + service.name)
                : button("stop", "Stop base app", "Stop base app of " + service.name)}
            </span>
          )}
        </div>
        {relations.length > 0 && <p className="text-xs wrap-anywhere text-muted-foreground">{relations.join(" · ")}</p>}
        {app?.update?.state === "starting" && <p className="text-xs text-muted-foreground">Preparing {app.update.commit.slice(0, 7)}</p>}
        {failure && (
          <>
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
              {failure.title && <span className="text-destructive">{failure.title}</span>}
              {failure.commit && <span className="text-muted-foreground">Retries when {app?.branch || "the base branch"} moves</span>}
              {state !== "failed" && <span className="ml-auto">{retry}</span>}
            </div>
            {failure.detail && (
              <section
                // A block that scrolls has to be reachable by keyboard.
                tabIndex={0}
                aria-label={"Why " + service.name + " failed"}
                className="max-h-80 overflow-y-auto rounded-md bg-muted px-3 py-2 font-mono text-xs wrap-anywhere whitespace-pre-wrap"
              >
                {failure.detail}
              </section>
            )}
          </>
        )}
        {refused && (
          <p role="status" className="text-xs text-destructive">
            {refusals[refused]}
          </p>
        )}
      </div>
    </li>
  );
}

export function Diagram({ url }: { url?: string }) {
  if (url) {
    return <iframe sandbox="" title="Architecture diagram" src={url} className="block h-full w-full border-0" />;
  }
  return (
    <section className="mx-auto max-w-2xl p-5 text-sm">
      <h2 className="mb-5 text-lg font-semibold tracking-tight">Architecture</h2>
      <Empty>
        <EmptyHeader>
          <EmptyTitle>No diagram yet</EmptyTitle>
          <EmptyDescription>This project has no saved architecture diagram.</EmptyDescription>
        </EmptyHeader>
      </Empty>
    </section>
  );
}
