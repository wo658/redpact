import type { ReactNode } from "react";
import type { BaseApp, StackService } from "@/api/generated/checkout";
import { Database, ExternalLink, Server } from "lucide-react";
import { Button } from "@/components/ui/button";
import { localUrl } from "@/lib/local-url";
import { Spinner } from "@/components/ui/spinner";
import { Badge } from "@/components/ui/badge";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/components/ui/accordion";
import { Alert, AlertTitle, AlertDescription } from "@/components/ui/alert";
import { Empty, EmptyHeader, EmptyTitle, EmptyDescription } from "@/components/ui/empty";

type Service = Pick<StackService, "name" | "state" | "uses" | "image" | "repo" | "detail"> & Partial<Pick<StackService, "kind" | "repoId">>;

export function Services({
  services,
  offline = false,
  onRetry,
  renderDetails,
}: {
  services: Service[];
  offline?: boolean;
  onRetry?: () => void;
  /** renderDetails adds rows of the service's own to its list. */
  renderDetails?: (service: Service) => ReactNode;
}) {
  return (
    <section className="mx-auto max-w-2xl p-5 text-sm">
      <h2 className="mb-5 text-lg font-semibold tracking-tight">Services</h2>
      {offline ? (
        <Alert>
          <AlertTitle>Docker is unavailable</AlertTitle>
          <AlertDescription>Service status is unavailable until Docker reconnects.</AlertDescription>
          <Button className="mt-2" variant="outline" size="sm" onClick={onRetry}>
            Check again
          </Button>
        </Alert>
      ) : !services.length ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>No services</EmptyTitle>
            <EmptyDescription>This project has no service definitions.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Accordion type="multiple">
          {services.map((service) => (
            <AccordionItem key={service.name} value={service.name}>
              <AccordionTrigger className="items-center gap-3">
                {service.image ? (
                  <Database className="size-4 text-muted-foreground" />
                ) : (
                  <Server className="size-4 text-muted-foreground" />
                )}
                <span className="min-w-0 flex-1 text-left break-all">{service.name}</span>
                <Badge variant="outline">
                  {service.state === "starting" && <Spinner aria-hidden="true" />}
                  <span className={service.state === "ready" ? "text-success" : "text-muted-foreground"}>
                    {{ ready: "Ready", starting: "Starting", down: "Down" }[service.state]}
                  </span>
                </Badge>
              </AccordionTrigger>
              <AccordionContent>
                <dl className="grid grid-cols-[auto_minmax(0,1fr)] break-words gap-x-6 gap-y-2 px-7 py-2 text-xs">
                  <dt className="text-muted-foreground">{service.image ? "Image" : "Repository"}</dt>
                  <dd className="font-mono break-all">{service.image ?? service.repo}</dd>
                  <dt className="text-muted-foreground">Dependencies</dt>
                  <dd>{service.uses?.join(", ") || "None"}</dd>
                  {service.detail && (
                    <>
                      <dt className="text-muted-foreground">Status</dt>
                      <dd>{service.detail}</dd>
                    </>
                  )}
                  {renderDetails?.(service)}
                </dl>
              </AccordionContent>
            </AccordionItem>
          ))}
        </Accordion>
      )}
    </section>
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

const baseAppStates = { starting: "Starting", running: "Running", failed: "Failed", stopped: "Stopped" };

/**
 * BaseAppRows are the rows of an app service for its repository's app
 * running at the tip of the base branch.
 */
export function BaseAppRows({
  app,
  pending = false,
  unreachable = false,
  onStart,
  onStop,
}: {
  app?: BaseApp;
  pending?: boolean;
  unreachable?: boolean;
  onStart: () => void;
  onStop: () => void;
}) {
  const state = app?.state ?? "stopped";
  const on = state === "running" || state === "starting";
  const failure = state === "failed" ? app?.detail : app?.update?.state === "failed" ? app.update.detail : "";
  const failedCommit = state === "failed" ? app?.commit : app?.update?.commit;
  return (
    <>
      <dt className="text-muted-foreground">Base branch app</dt>
      <dd className="flex flex-col items-start gap-2">
        <div className="flex w-full items-center gap-2">
          <Badge variant="outline">
            {state === "starting" && <Spinner aria-hidden="true" />}
            <span className={state === "running" ? "text-success" : "text-muted-foreground"}>{baseAppStates[state]}</span>
          </Badge>
          {state === "running" && app?.commit && (
            <span className="text-muted-foreground">{(app.branch ? app.branch + " at " : "") + app.commit.slice(0, 7)}</span>
          )}
          <Button className="ml-auto" variant="outline" size="sm" disabled={pending} onClick={on ? onStop : onStart}>
            {pending && <Spinner aria-hidden="true" />}
            {on ? "Stop base app" : "Start base app"}
          </Button>
        </div>
        {state === "running" && app?.url && (
          <a
            href={localUrl(app.url)}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1 font-mono underline-offset-2 hover:underline"
          >
            {app.url}
            <ExternalLink aria-hidden="true" className="size-3" />
          </a>
        )}
        {app?.update?.state === "starting" && <span className="text-muted-foreground">Preparing {app.update.commit.slice(0, 7)}</span>}
        {failure && (
          <p className="font-mono whitespace-pre-wrap break-words text-muted-foreground">
            {(failedCommit ? failedCommit.slice(0, 7) + " failed: " : "") + failure}
          </p>
        )}
        {unreachable && <span className="text-muted-foreground">Couldn’t reach the runtime.</span>}
      </dd>
    </>
  );
}
