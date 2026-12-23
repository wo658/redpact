import { InlineAlert } from "@/components/ui/alert";
// Adapted from ln-dev7/circle, components/common/agent/agent-chat (MIT, licenses/circle.txt).
import { useState, useEffect, useRef, useSyncExternalStore } from "react";
import { DropdownMenu, DropdownMenuTrigger, DropdownMenuContent, DropdownMenuItem } from "@/components/ui/dropdown-menu";
import { ArrowUp, X, Plus, Maximize2, Minimize2, MousePointer2, Square } from "lucide-react";
import type { AgentRecord, AgentItem } from "@/api/generated/evidence";
import { Button } from "@/components/ui/button";
import { ResizablePane } from "@/components/ui/resizable";
import { Textarea } from "@/components/ui/textarea";
import { useHold } from "./resume";
import { useResource, type Read, type Write } from "./resource";

type Conversation = {
  draft: string;
  messages: AgentRecord[];
  busy: boolean;
  error: boolean;
};

const empty: Conversation = { draft: "", messages: [], busy: false, error: false };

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
  async function send() {
    const message = draft.trim();
    if (!message || busy || disabled) {
      return;
    }
    store.update(conversation, { busy: true, error: false });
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
            <Answer read={read} write={write} record={record} onFinished={onSent} />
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
export function Answer({ read, write, record, onFinished }: { read: Read; write?: Write; record: AgentRecord; onFinished: () => void }) {
  const [revision, setRevision] = useState(0);
  const [stopping, setStopping] = useState(false);
  const output = useResource<AgentItem[]>(read, "agents/" + encodeURIComponent(record.id) + "/output", revision);
  const status = useResource<AgentRecord[]>(
    read,
    record.state === "running" ? "agents?checkout=" + encodeURIComponent(record.checkoutId) : "",
    revision,
  );
  const running = (status.data?.find((a) => a.id === record.id) ?? record).state === "running";
  const completed = useRef(false);
  useEffect(() => {
    if (record.state === "running" && !running && !completed.current) {
      completed.current = true;
      onFinished();
    }
  }, [record.state, running, onFinished]);
  useEffect(() => {
    if (!running || status.failed || output.failed) {
      return;
    }
    const timer = setInterval(() => setRevision((n) => n + 1), 1500);
    return () => clearInterval(timer);
  }, [running, status.failed, output.failed]);
  const final = useResource<AgentItem[]>(
    read,
    !running && record.state === "running" ? "agents/" + encodeURIComponent(record.id) + "/output" : "",
    0,
  );
  const text = (final.data ?? output.data ?? [])
    .filter((item) => item.kind === "text" || item.kind === "error")
    .map((item) => item.text)
    .join("\n");
  return (
    <div>
      {text}
      {output.failed || status.failed || final.failed ? (
        <InlineAlert>Couldn’t load the reply.</InlineAlert>
      ) : running ? (
        <>
          {" …"}
          {write && (
            <Button
              size="xs"
              variant="ghost"
              className="ml-2 text-muted-foreground"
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
          )}
        </>
      ) : !text && !output.loading && !final.loading ? (
        "No reply received."
      ) : null}
    </div>
  );
}
