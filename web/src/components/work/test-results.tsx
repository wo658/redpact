import { InlineAlert } from "@/components/ui/alert";
import { useState } from "react";
import { useResource, type Read } from "../app/resource";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ResizablePane } from "@/components/ui/resizable";
import { Button } from "@/components/ui/button";
import type { Run } from "@/api/generated/evidence";
import { CircleCheck, CircleX, Clock3, CircleHelp } from "lucide-react";
import type { Test } from "@/api/generated/evidence";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/components/ui/accordion";
import { Badge } from "@/components/ui/badge";
import { Empty, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Spinner } from "@/components/ui/spinner";

function Comparison({ test, base }: { test: Test; base: string }) {
  switch (test.state) {
    case "new_failure":
      // A test that fails on both sides is new only in some of its cases.
      return <span>{test.base?.result === "failed" ? "Fails in new ways compared with " + base : "Passed on " + base}</span>;
    case "broken_on_base":
      return <span>Also failed on {base}</span>;
    case "flaky":
      return <span>Passed and failed on the same code</span>;
    case "not_compared":
      return <span>No comparison with {base}</span>;
    default:
      return null;
  }
}

function Outcome({ test }: { test: Test }) {
  if (test.status === "running") {
    return (
      <Badge variant="secondary">
        <Spinner aria-hidden="true" />
        Running
      </Badge>
    );
  }
  if (test.status !== "finished") {
    return (
      <Badge variant="secondary">
        <Clock3 aria-hidden="true" />
        {test.status === "queued" ? "Queued" : "Canceled"}
      </Badge>
    );
  }
  if (test.result === "passed") {
    return (
      <Badge variant="success">
        <CircleCheck aria-hidden="true" />
        Passed
      </Badge>
    );
  }
  if (test.result === "failed") {
    return (
      <Badge variant="destructive">
        <CircleX aria-hidden="true" />
        Failed
      </Badge>
    );
  }
  return (
    <Badge variant="secondary">
      <CircleHelp aria-hidden="true" />
      {test.result || "No result"}
    </Badge>
  );
}

function TestLog({ read, runId, name }: { read: Read; runId: string; name: string }) {
  const [show, setShow] = useState(false);
  const log = useResource<string>(read, show ? "runs/" + encodeURIComponent(runId) + "/logs/" + encodeURIComponent(name) : "", 0);
  return (
    <>
      <Button variant="outline" size="sm" className="self-start" aria-expanded={show} onClick={() => setShow(!show)}>
        {show ? "Hide log" : "View log"}
      </Button>
      {show &&
        (log.loading ? (
          <p role="status">Loading log…</p>
        ) : log.failed || typeof log.data !== "string" ? (
          <InlineAlert>Couldn’t load log.</InlineAlert>
        ) : (
          <div>
            <ResizablePane
              as="pre"
              name="test-log"
              label="Log height"
              edge="bottom"
              min={96}
              max={1600}
              tabIndex={0}
              className="max-h-[var(--pane-size,24rem)] overflow-auto rounded-md bg-muted p-3 text-xs"
            >
              {log.data || "Empty log"}
            </ResizablePane>
          </div>
        ))}
    </>
  );
}

type RunSummary = Pick<Run, "status" | "result" | "startedAt" | "scope" | "base">;
function describe(run: RunSummary) {
  const scope =
    run.scope === "full" ? "Full run" : run.scope === "change" ? "Changed tests" : run.scope === "named" ? "Selected tests" : "Run";
  const date = run.startedAt
    ? new Date(run.startedAt).toLocaleString("en-US", { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" })
    : null;
  return [date, scope, run.result ?? run.status].filter(Boolean).join(" · ");
}

function RunChoice({ id, read, current, onPick }: { id: string; read?: Read; current?: string; onPick: (id: string) => void }) {
  const info = useResource<RunSummary>(read ?? emptyRead, read ? "runs/" + encodeURIComponent(id) : "", 0);
  return (
    <Button
      variant={id === current ? "secondary" : "ghost"}
      title={id}
      aria-pressed={id === current}
      size="sm"
      className="h-auto max-w-full whitespace-normal wrap-anywhere"
      onClick={() => onPick(id)}
    >
      {info.data?.status ? describe(info.data) : id}
    </Button>
  );
}
async function emptyRead() {
  return null;
}

/** Show recorded outcomes and base comparisons independently of the merge verdict. */
export function TestResults({ tests, base, read, runId }: { tests: Test[]; base?: string; read?: Read; runId?: string }) {
  if (!tests.length) {
    return (
      <Empty>
        <EmptyHeader>
          <EmptyTitle>No test results yet</EmptyTitle>
        </EmptyHeader>
      </Empty>
    );
  }
  return (
    <Accordion type="multiple">
      {tests.map((test) => (
        <AccordionItem value={test.name} key={test.name}>
          <AccordionTrigger>
            <span className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
              <span className="mr-auto wrap-anywhere">{test.name}</span>
              {test.durationMs !== undefined && (
                <span className="text-xs text-muted-foreground tabular-nums">{(test.durationMs / 1000).toFixed(2)} s</span>
              )}
              <span className="text-xs text-muted-foreground">
                <Comparison test={test} base={base || "the base branch"} />
              </span>
              <Outcome test={test} />
            </span>
          </AccordionTrigger>
          <AccordionContent>
            <div className="flex flex-col gap-2">
              <code className="wrap-anywhere">{test.command}</code>
              <div className="flex flex-wrap gap-3 wrap-anywhere text-muted-foreground">
                {test.exitCode !== undefined && <span>Exit code {test.exitCode}</span>}

                {test.base && test.state !== "new_failure" && test.state !== "broken_on_base" && (
                  <span>
                    {base || "Base branch"} · {test.base.result}
                  </span>
                )}
              </div>
              {test.detail && <p className="wrap-anywhere">{test.detail}</p>}
              {test.cases?.map((item, i) => (
                <div key={i} className="border-l-2 border-destructive pl-3 wrap-anywhere">
                  <p className="font-medium">{[item.suite, item.name].filter(Boolean).join(" / ")}</p>
                  {item.message && <p className="mt-1 font-mono text-xs whitespace-pre-wrap">{item.message}</p>}
                </div>
              ))}
              {read && runId && <TestLog read={read} runId={runId} name={test.name} />}
            </div>
          </AccordionContent>
        </AccordionItem>
      ))}
    </Accordion>
  );
}

export function WorktreeTests({
  read,
  branch,
  base,
  run,
  tests,
  commandsLoading,
  commandsFailed,
  history,
  onHistory,
  ids,
  current,
  onPick,
  running,
  busy,
  onRun,
}: {
  read?: Read;
  branch: string;
  base?: string;
  run: { data?: RunSummary & Pick<Run, "tests">; loading: boolean; failed?: boolean };
  tests: Pick<Test, "name" | "command">[];
  commandsLoading?: boolean;
  commandsFailed?: boolean;
  history: boolean;
  onHistory: (open: boolean) => void;
  ids: string[];
  current?: string;
  onPick: (id: string) => void;
  running: boolean;
  busy?: boolean;
  onRun: () => void;
}) {
  return (
    <div className="mx-auto max-w-5xl px-5 py-7 lg:px-10">
      <div className="mb-6 flex flex-wrap items-center gap-2">
        <div className="mr-auto">
          <h1 className="text-xl font-semibold tracking-tight">Tests</h1>
          <p className="mt-1 text-xs text-muted-foreground">
            {run.data ? describe(run.data) : tests.length + " configured"} · {branch}
          </p>
        </div>
        <Button variant="ghost" size="sm" aria-expanded={history} onClick={() => onHistory(!history)}>
          Run history
        </Button>
        <Button
          variant="outline"
          size="sm"
          disabled={busy || running || commandsLoading || commandsFailed || !tests.length}
          onClick={onRun}
        >
          {running ? "Running…" : "Run all tests"}
        </Button>
      </div>
      {history && (
        <section className="mb-5 flex flex-wrap items-center gap-2 border-y py-2">
          <h2 className="font-semibold">Recent runs</h2>
          {ids.length ? ids.map((id) => <RunChoice key={id} id={id} read={read} current={current} onPick={onPick} />) : "No runs yet"}
        </section>
      )}
      <div className="border-y py-2">
        {run.loading || (!run.data && commandsLoading) ? (
          "Loading tests…"
        ) : run.failed && !run.data ? (
          <InlineAlert>Couldn’t load results.</InlineAlert>
        ) : run.data ? (
          <TestResults key={current} tests={run.data.tests ?? []} base={run.data.base?.branch ?? base} read={read} runId={current} />
        ) : commandsFailed ? (
          <InlineAlert>Couldn’t load tests.</InlineAlert>
        ) : tests.length ? (
          <Table aria-label="Configured tests">
            <TableHeader>
              <TableRow>
                <TableHead>Test</TableHead>
                <TableHead>Command</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {tests.map((test) => (
                <TableRow key={test.name}>
                  <TableCell className="font-medium">{test.name}</TableCell>
                  <TableCell className="whitespace-normal">
                    <code className="wrap-anywhere text-xs">{test.command}</code>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        ) : (
          <p className="p-5 text-muted-foreground">No tests configured</p>
        )}
      </div>
    </div>
  );
}
