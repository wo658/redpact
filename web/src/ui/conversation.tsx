import { Button } from "@openai/apps-sdk-ui/components/Button";
import { ArrowDown } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";
import { StickToBottom, useStickToBottomContext } from "use-stick-to-bottom";
import { Markdown } from "./markdown";

// The parts of an agent conversation, after Vercel's AI Elements
// (Conversation, Message, Response), drawn with this app's controls.

// Conversation is the scrolling log. It stays at the newest message while an
// answer grows, until the person scrolls up to read.
export function Conversation({ label, children }: { label: string; children: ReactNode }) {
  return (
    <StickToBottom className="conv" initial="instant" resize="smooth" role="log" aria-label={label}>
      <StickToBottom.Content className="conv-content">{children}</StickToBottom.Content>
      <ConversationScrollButton />
    </StickToBottom>
  );
}

// ConversationScrollButton brings back the newest message after the person
// scrolled away from it.
function ConversationScrollButton() {
  const { isAtBottom, scrollToBottom } = useStickToBottomContext();
  if (isAtBottom) {
    return null;
  }
  return (
    <span className="conv-scroll">
      <Button
        color="secondary"
        variant="outline"
        size="sm"
        pill
        uniform
        aria-label="Scroll to the latest"
        onClick={() => void scrollToBottom()}
      >
        <ArrowDown className="icon" aria-hidden="true" />
      </Button>
    </span>
  );
}

// ConversationEmptyState fills an empty log with what it is for.
export function ConversationEmptyState({ icon, title, description }: { icon?: ReactNode; title: string; description: string }) {
  return (
    <div className="conv-empty">
      {icon}
      <p className="t-strong">{title}</p>
      <p className="t-meta">{description}</p>
    </div>
  );
}

// Message is one side of a turn: the person's question on the right, the
// agent's answer on the left.
export function Message({ from, ...props }: { from: "user" | "assistant" } & ComponentProps<"article">) {
  return <article {...props} className={`msg msg-${from}${props.className ? ` ${props.className}` : ""}`} />;
}

// MessageContent holds what a side said; the person's sits in a bubble.
export function MessageContent(props: ComponentProps<"div">) {
  return <div {...props} className={`msg-content${props.className ? ` ${props.className}` : ""}`} />;
}

// MessageResponse is an agent's answer, which agents write in Markdown.
export function MessageResponse({ text }: { text: string }) {
  return <Markdown text={text} className="msg-response" />;
}
