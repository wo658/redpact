import { uiCopy } from "../../ui/copy";
import { Button } from "@openai/apps-sdk-ui/components/Button";
import { Textarea } from "@openai/apps-sdk-ui/components/Textarea";
import { ArrowUp, CornerDownLeft, MessageCircleQuestionMark, Plus, Square } from "lucide-react";
import { useId, useState } from "react";
import { useClient } from "../../api/context";
import { useAgentOutput, useAgents } from "../../api/queries";
import type { AgentItem, AgentRecord } from "../../api/types";
import { askRefusal, conversations, endText, working } from "../../model/agents";
import { toolFile } from "../../model/review";
import { FileIcon } from "../../ui/code";
import { Conversation, ConversationEmptyState, Message, MessageContent, MessageResponse } from "../../ui/conversation";
import { RedpactMark } from "../../ui/RedpactMark";
import { Status } from "../../ui/status";

// AskPanel sits beside the report: the person asks, an agent
// Redpact starts reads the worktree and answers. That agent only reads. A
// conversation reviews the report version it started on; a newer summary
// starts a new one.
export function AskPanel({
  checkoutId,
  version,
  onUseAnswer,
  request = null,
}: {
  checkoutId: string;
  // The report version under review; undefined when the report did not load.
  version: number | undefined;
  // Opens the change request dialog with an answer.
  onUseAnswer: ((text: string) => void) | null;
  // Asking the agent to change its work starts here, beside the question:
  // "Request a fix…" while the work is blocked, "Request changes…" while it
  // waits for a decision. Each opens its dialog.
  request?: { label: string; onSelect: () => void } | null;
}) {
  const client = useClient();
  const agents = useAgents(checkoutId);
  const titleId = useId();
  const [question, setQuestion] = useState("");
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<string>();
  // The conversation shown: undefined follows the newest, null is a new one.
  const [picked, setPicked] = useState<string | null>();

  const records = agents.data ?? [];
  const all = conversations(records);
  const shown = picked === null ? undefined : (all.find((c) => c.session === picked) ?? all[0]);
  const running = working(records);
  const reviewed = shown?.turns[0].reportVersion;
  // A conversation about an older summary is read, not continued.
  const outdated = shown !== undefined && version !== undefined && reviewed !== version;

  const act = (call: Promise<unknown>, done?: () => void) => {
    setBusy(true);
    setRefusal(undefined);
    call.then(
      () => {
        setBusy(false);
        done?.();
        agents.refresh();
      },
      (e: Error) => {
        setBusy(false);
        setRefusal(askRefusal(e.message));
        agents.refresh();
      },
    );
  };
  const send = () => {
    const text = question.trim();
    if (text === "" || busy || running) {
      return;
    }
    act(
      client.ask(checkoutId, text, outdated ? undefined : shown?.session).then((r) => setPicked(r.session ?? undefined)),
      () => setQuestion(""),
    );
  };

  return (
    <section className="card ask" aria-labelledby={titleId}>
      <div className="card-head has-tools">
        <h2 className="t-section" id={titleId}>
          Ask
        </h2>
        <span className="ask-head-tools">
          {all.length > 1 && (
            <select aria-label="Conversation" value={shown?.session ?? ""} onChange={(e) => setPicked(e.target.value)}>
              {picked === null && <option value="">New conversation</option>}
              {all.map((c) => (
                <option key={c.session} value={c.session}>
                  v{c.turns[0].reportVersion} · {c.turns[0].message}
                </option>
              ))}
            </select>
          )}
          {running && (
            <Button color="secondary" variant="ghost" size="sm" pill disabled={busy} onClick={() => act(client.stopAgent(running.id))}>
              <Square className="icon" aria-hidden="true" />
              {running.role === "merge" ? uiCopy.askPanel.stopAgent : "Stop"}
            </Button>
          )}
          <Button
            color="secondary"
            variant="ghost"
            size="sm"
            pill
            uniform
            aria-label="New conversation"
            disabled={busy || shown === undefined}
            onClick={() => setPicked(null)}
          >
            <Plus className="icon" aria-hidden="true" />
          </Button>
        </span>
      </div>
      <Conversation label="Conversation">
        <Status loading={agents.loading} error={agents.error} />
        {!shown && !agents.loading && !agents.error && (
          <ConversationEmptyState
            icon={<MessageCircleQuestionMark className="icon" aria-hidden="true" />}
            title={uiCopy.askPanel.askAboutReport}
            description={uiCopy.askPanel.introduction}
          />
        )}
        {outdated && <p className="t-meta">{uiCopy.askPanel.versionChanged(reviewed, version)}</p>}
        {shown?.turns.map((t) => (
          <Turn key={t.id} record={t} onUseAnswer={outdated ? null : onUseAnswer} />
        ))}
        {refusal && (
          <p role="alert" className="tone-idle">
            {refusal}
          </p>
        )}
      </Conversation>
      <form
        className="ask-compose"
        aria-label="Ask about this report"
        onSubmit={(e) => {
          e.preventDefault();
          send();
        }}
      >
        <Textarea
          rows={2}
          aria-label="Question"
          value={question}
          placeholder={shown && !outdated ? "Ask a follow-up" : uiCopy.askPanel.askAboutReport}
          onChange={(e) => setQuestion(e.target.value)}
          onKeyDown={(e) => {
            // Enter sends; Shift+Enter starts a new line.
            if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
              e.preventDefault();
              send();
            }
          }}
        />
        {request && (
          <Button type="button" className="ask-request" color="secondary" variant="ghost" size="xs" pill onClick={request.onSelect}>
            {request.label}
          </Button>
        )}
        <Button
          type="submit"
          color={question.trim() === "" ? "secondary" : "primary"}
          variant={question.trim() === "" ? "soft" : "solid"}
          size="sm"
          pill
          uniform
          aria-label="Send"
          disabled={busy || Boolean(running) || question.trim() === ""}
        >
          <ArrowUp className="icon" aria-hidden="true" />
        </Button>
      </form>
    </section>
  );
}

// Turn is one question and what the agent did and said to answer it. What
// it used stays open while it works and folds away once it has answered.
function Turn({ record, onUseAnswer }: { record: AgentRecord; onUseAnswer: ((text: string) => void) | null }) {
  const output = useAgentOutput(record.id);
  const items = output.data ?? [];
  const ended = endText(record);
  const tools = items.filter((i) => i.kind === "tool");
  const said = items.filter((i) => i.kind !== "tool");
  const running = record.state === "running";
  const answer = items
    .filter((i) => i.kind === "text")
    .map((i) => i.text)
    .join("\n\n");
  return (
    <>
      <Message from="user" aria-label="Question">
        <MessageContent>{record.message}</MessageContent>
      </Message>
      <Message from="assistant" aria-label="Answer">
        <RedpactMark className="ask-avatar" />
        <MessageContent>
          {tools.length > 0 && (
            <details className="msg-tools" open={running || undefined}>
              <summary className="t-meta">{tools.length === 1 ? "Used 1 tool" : `Used ${tools.length} tools`}</summary>
              <ul className="t-meta mono" aria-label="What the agent used">
                {tools.map((t, i) => (
                  <ToolLine key={i} item={t} />
                ))}
              </ul>
            </details>
          )}
          {said.map((item, i) =>
            item.kind === "text" ? (
              <MessageResponse key={i} text={item.text ?? ""} />
            ) : (
              <p key={i} className="ask-text mono tone-idle">
                {item.text}
              </p>
            ),
          )}
          {running && <p className="t-meta">Answering…</p>}
          {output.error && <Status loading={false} error={output.error} />}
          {ended && <p className="tone-idle">{ended}</p>}
          {record.state === "exited" && answer && onUseAnswer && (
            <div>
              <Button color="secondary" variant="outline" size="sm" pill onClick={() => onUseAnswer(answer)}>
                <CornerDownLeft className="icon" aria-hidden="true" />
                Use as change request
              </Button>
            </div>
          )}
        </MessageContent>
      </Message>
    </>
  );
}

// ToolLine is one tool the agent used: a file it read with its icon, or the
// pattern or command it ran.
function ToolLine({ item }: { item: AgentItem }) {
  const file = toolFile(item);
  return (
    <li className="file-label" title={item.text}>
      <span>{item.tool}</span>
      {file && <FileIcon path={file} />}
      {item.text && <span className="ell">{item.text}</span>}
    </li>
  );
}
