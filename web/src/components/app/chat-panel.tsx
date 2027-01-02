import { InlineAlert } from "@/components/ui/alert";
// Adapted from ln-dev7/circle, components/common/agent/agent-chat (MIT, licenses/circle.txt).
import { useState, useEffect, useRef, useSyncExternalStore } from "react";
import { DropdownMenu, DropdownMenuTrigger, DropdownMenuContent, DropdownMenuItem } from "@/components/ui/dropdown-menu";
import { ArrowUp, Check, ChevronRight, X, Plus, Maximize2, Minimize2, MousePointer2, Square, SquarePen } from "lucide-react";
import type { AgentRecord, AgentItem } from "@/api/generated/evidence";
import { Button } from "@/components/ui/button";
import { ResizablePane } from "@/components/ui/resizable";
import { Textarea } from "@/components/ui/textarea";
import { cn } from "@/lib/utils";
import { onAgent } from "./agent-events";
import { AgentRichText } from "./agent-rich-text";
import { useHold } from "./resume";
import { useResource, type Read, type Write } from "./resource";

type Conversation = {
  draft: string;
  messages: AgentRecord[];
  busy: boolean;
  error: boolean;
  // settled is a conversation this page already read, sent to or cleared, so
  // the recorded one is not brought back over it.
  settled: boolean;
};

const empty: Conversation = { draft: "", messages: [], busy: false, error: false, settled: false };

// Chats is what a new page needs of the conversations.
export type Chats = Record<string, Pick<Conversation, "draft" | "messages">>;

// Scope conversations to one mounted app. Replies may arrive while another checkout is open.
export function createChatStore(saved: Chats = {}) {
  const chats = new Map<string, Conversation>(Object.entries(saved).map(([path, chat]) => [path, { ...empty, ...chat }]));
  const listeners = new Set<() => void>();
  return {
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    snapshot(): Chats {
      return Object.fromEntries([...chats].map(([path, { draft, messages }]) => [path, { draft, messages }]));
    },
    get(path: string) {
      return chats.get(path) ?? empty;
    },
    update(path: string, patch: Partial<Conversation>) {
      chats.set(path, { ...(chats.get(path) ?? empty), ...patch });
      listeners.forEach((notify) => notify());
    },
  };
}

// lastConversation picks the newest recorded conversation about a report
// version, oldest question first.
function lastConversation(records: AgentRecord[], version: number) {
  const asked = records
    .filter((r) => r.role === "ask" && r.reportVersion === version && r.session)
    .toSorted((a, b) => Date.parse(a.startedAt) - Date.parse(b.startedAt));
  return asked.filter((r) => r.session === asked.at(-1)?.session);
}

export function ChatPanel({
  chatStore,
  reportVersion,
  earlierVersion = false,
  disabled = false,
  read,
  write,
  path,
  onClose,
  onSent,
}: {
  disabled?: boolean;
  reportVersion?: number;
  earlierVersion?: boolean;
  chatStore?: ReturnType<typeof createChatStore>;
  read: Read;
  write: Write;
  path: string;
  onClose: () => void;
  onSent: () => void;
}) {
  const [expanded, setExpanded] = useState(false);
  const [local] = useState(createChatStore);
  const store = chatStore ?? local;
  const conversation = path + "@" + reportVersion;
  const { draft, messages, busy, error } = useSyncExternalStore(store.subscribe, () => store.get(conversation));
  useHold(busy);
  function setDraft(value: string) {
    store.update(conversation, { draft: value, error: false });
  }
  const input = useRef<HTMLTextAreaElement>(null);
  const log = useRef<HTMLDivElement>(null);
  const last = messages.at(-1);
  useEffect(() => {
    if (reportVersion === undefined || store.get(conversation).settled || store.get(conversation).messages.length) {
      return;
    }
    const controller = new AbortController();
    read("agents?checkout=" + path.slice("checkouts/".length), controller.signal).then(
      (records) => {
        const now = store.get(conversation);
        if (!controller.signal.aborted && Array.isArray(records) && !now.settled && !now.busy) {
          store.update(conversation, { messages: lastConversation(records as AgentRecord[], reportVersion), settled: true });
        }
      },
      // Without the records the chat starts empty, as a new one does.
      () => {},
    );
    return () => controller.abort();
  }, [read, path, reportVersion, conversation, store]);
  async function send() {
    const message = draft.trim();
    if (!message || busy || disabled) {
      return;
    }
    store.update(conversation, { busy: true, error: false, settled: true });
    try {
      const record = (await write(path + "/questions", { message, session: last?.session ?? "" })) as AgentRecord;
      store.update(conversation, { messages: [...messages, { ...record, message }], draft: "", busy: false });
      onSent();
    } catch {
      store.update(conversation, { busy: false, error: true });
    }
  }
  useEffect(() => {
    const node = log.current;
    if (node && messages.length) {
      node.scrollTop = node.scrollHeight;
    }
  }, [messages]);
  return (
    <ResizablePane
      as="aside"
      name="chat"
      label="Agent chat width"
      edge="left"
      min={288}
      max={960}
      handleClassName={expanded ? "hidden" : "hidden md:block"}
      aria-label="Ask Agent"
      className={
        "absolute inset-2 z-10 flex min-h-0 flex-col overflow-hidden rounded-xl border bg-card shadow-xs " +
        (expanded ? "" : "md:static md:mr-3 md:mb-3 md:w-[var(--pane-size,clamp(18rem,34%,388px))] md:max-w-[70%] md:shrink-0")
      }
    >
      <div className="flex h-11 shrink-0 items-center gap-1 border-b px-3">
        <h2 className="mr-auto flex items-center gap-2 text-[13px] font-medium">
          <MousePointer2 className="size-4 fill-current" />
          {messages.length ? "Agent chat" : "New chat"}
        </h2>
        {messages.length > 0 && (
          <Button
            className="text-muted-foreground"
            variant="ghost"
            size="icon-sm"
            aria-label="New chat"
            disabled={busy}
            onClick={() => {
              store.update(conversation, { messages: [], error: false, settled: true });
              input.current?.focus();
            }}
          >
            <SquarePen />
          </Button>
        )}
        <Button
          className="hidden text-muted-foreground md:inline-flex"
          variant="ghost"
          size="icon-sm"
          aria-label={expanded ? "Restore chat" : "Expand chat"}
          onClick={() => setExpanded(!expanded)}
        >
          {expanded ? <Minimize2 /> : <Maximize2 />}
        </Button>
        <Button
          variant="ghost"
          className="text-muted-foreground"
          size="icon-sm"
          aria-label="Close chat"
          onClick={() => {
            setExpanded(false);
            onClose();
          }}
        >
          <X />
        </Button>
      </div>
      <div
        ref={log}
        role="log"
        className="flex flex-1 flex-col gap-5 overflow-auto p-5 text-sm leading-6 wrap-anywhere whitespace-pre-wrap"
      >
        {messages.map((record) => (
          <div key={record.id} className="flex flex-col gap-4">
            <p className="max-w-[90%] self-end rounded-lg rounded-br-sm bg-accent px-4 py-2 text-accent-foreground">{record.message}</p>
            <Answer
              read={read}
              write={write}
              record={record}
              onFinished={(done) => {
                // Keep the finished record's CLI-assigned session ID for follow-up turns.
                const now = store.get(conversation);
                store.update(conversation, {
                  messages: now.messages.map((m) => (m.id === done.id ? { ...done, message: m.message } : m)),
                });
                onSent();
              }}
            />
          </div>
        ))}
        {error && <InlineAlert>Couldn’t send your message. Check the report and agent connection.</InlineAlert>}
      </div>
      <form
        className="m-3 flex shrink-0 items-end gap-1 rounded-[22px] border bg-card p-1.5 shadow-xs focus-within:border-foreground/30"
        onSubmit={(e) => {
          e.preventDefault();
          void send();
        }}
      >
        <Textarea
          ref={input}
          rows={1}
          aria-label="Message"
          placeholder={earlierVersion ? "Select the latest report to chat" : "Ask or request a change…"}
          disabled={busy || disabled}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
              e.preventDefault();
              void send();
            }
          }}
          className="max-h-40 min-h-7 min-w-0 flex-1 resize-none rounded-2xl border-0 bg-transparent px-2 py-1 leading-5 shadow-none focus-visible:ring-0 dark:bg-transparent"
        />
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              className="rounded-full text-muted-foreground"
              aria-label="Suggested questions"
              disabled={!!draft || busy || disabled}
            >
              <Plus />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent
            side="top"
            align="end"
            className="w-48 rounded-xl p-1 shadow-md"
            onCloseAutoFocus={(e) => {
              e.preventDefault();
              input.current?.focus();
            }}
          >
            {[
              ["Summarize changes", "Summarize the changes and explain why they were made."],
              ["Check risks", "Which changes should I review most closely before merging?"],
              ["Review tests", "What did the tests cover and what might still be untested?"],
            ].map(([name, prompt]) => (
              <DropdownMenuItem key={name} onSelect={() => setDraft(prompt)}>
                {name}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
        <Button
          size="icon-sm"
          variant={draft.trim() ? "default" : "outline"}
          className="rounded-full"
          type="submit"
          aria-label="Send message"
          disabled={busy || disabled || !draft.trim()}
        >
          <ArrowUp />
        </Button>
      </form>
    </ResizablePane>
  );
}

// stepLabel says in a few words what a tool call did.
function stepLabel({ tool = "", text = "" }: AgentItem) {
  switch (tool) {
    case "Read":
      return "Read " + text.slice(text.lastIndexOf("/") + 1);
    case "Grep":
    case "Glob":
      return "Searched " + text;
    case "Bash":
      return "Ran " + text;
  }
  return text ? tool + " " + text : tool;
}

function seconds(record: AgentRecord) {
  return record.endedAt ? Math.max(1, Math.round((Date.parse(record.endedAt) - Date.parse(record.startedAt)) / 1000)) : 1;
}

// Steps shows what the agent does while it works, and folds that away under
// the time it took once it has answered.
function Steps({ items, record, running }: { items: AgentItem[]; record: AgentRecord; running: boolean }) {
  const [open, setOpen] = useState(false);
  const now = useRef<HTMLDivElement>(null);
  const steps = items.filter((item) => item.kind === "tool");
  const acting = items.at(-1)?.kind === "tool";
  const shown = items.length;
  useEffect(() => {
    if (running && shown) {
      now.current?.scrollIntoView?.({ block: "nearest" });
    }
  }, [running, shown]);
  if (running) {
    return (
      <div ref={now} className="flex min-w-0 flex-col gap-1.5 whitespace-normal">
        {steps.map((step, index) => (
          <span
            key={index}
            title={step.text}
            className={cn("truncate text-muted-foreground", acting && index === steps.length - 1 && "animate-pulse")}
          >
            {stepLabel(step)}
          </span>
        ))}
        {!acting && <span className="animate-pulse text-muted-foreground">Thinking…</span>}
      </div>
    );
  }
  if (!steps.length) {
    return null;
  }
  const took = seconds(record);
  return (
    <>
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex w-fit items-center gap-1 text-xs text-muted-foreground hover:text-foreground"
      >
        {record.state === "exited" ? `Worked for ${took} ${took === 1 ? "second" : "seconds"}` : "Stopped"}
        <ChevronRight className={cn("size-3 transition-transform", open && "rotate-90")} />
      </button>
      {open && (
        <div className="flex min-w-0 flex-col gap-1 border-l pl-3 text-xs whitespace-normal text-muted-foreground">
          {steps.map((step, index) => (
            <span key={index} title={step.text} className="flex min-w-0 items-center gap-1.5">
              <Check className="size-3 shrink-0" />
              <span className="truncate">{stepLabel(step)}</span>
            </span>
          ))}
        </div>
      )}
    </>
  );
}

export function Answer({
  read,
  write,
  record,
  onFinished,
}: {
  read: Read;
  write?: Write;
  record: AgentRecord;
  onFinished: (record: AgentRecord) => void;
}) {
  const [revision, setRevision] = useState(0);
  const [stopping, setStopping] = useState(false);
  const outputPath = "agents/" + encodeURIComponent(record.id) + "/output";
  const output = useResource<AgentItem[]>(read, outputPath, revision);
  const status = useResource<AgentRecord[]>(
    read,
    record.state === "running" ? "agents?checkout=" + encodeURIComponent(record.checkoutId) : "",
    revision,
  );
  const current = status.data?.find((a) => a.id === record.id) ?? record;
  const running = current.state === "running";
  const completed = useRef(false);
  useEffect(() => {
    if (record.state === "running" && !running && !completed.current) {
      completed.current = true;
      onFinished(current);
    }
  }, [record.state, running, current, onFinished]);
  // The output read beside the last status may predate the answer.
  const final = useResource<AgentItem[]>(read, !running && record.state === "running" ? outputPath : "", revision);
  const failed = output.failed || status.failed || final.failed;
  useEffect(() => {
    if (!running && !failed) {
      return;
    }
    const again = () => setRevision((n) => n + 1);
    const stop = onAgent(record.id, again);
    // Events can be missed, and a failed read has none to wait for.
    const timer = setInterval(again, 2000);
    return () => {
      stop();
      clearInterval(timer);
    };
  }, [running, failed, record.id]);
  const items = final.data ?? output.data ?? [];
  const text = items
    .filter((item) => item.kind === "text" || item.kind === "error")
    .map((item) => item.text)
    .join("\n");
  return (
    <div className="flex min-w-0 flex-col items-start gap-2">
      <Steps items={items} record={current} running={running} />
      {text && <AgentRichText content={text} />}
      {failed ? (
        <InlineAlert>Couldn’t load the reply.</InlineAlert>
      ) : running ? (
        write && (
          <Button
            size="xs"
            variant="ghost"
            className="-ml-2 text-muted-foreground"
            aria-label="Stop agent"
            disabled={stopping}
            onClick={() => {
              setStopping(true);
              write("agents/" + encodeURIComponent(record.id) + ":stop", {}).then(
                () => setRevision((n) => n + 1),
                () => setStopping(false),
              );
            }}
          >
            <Square className="fill-current" />
            Stop
          </Button>
        )
      ) : !text && !output.loading && !final.loading ? (
        "No reply received."
      ) : null}
    </div>
  );
}
