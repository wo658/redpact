import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { AgentItem } from "@/api/generated/evidence";
import { announceAgent } from "./agent-events";
import { ChatPanel, createChatStore } from "./chat-panel";

afterEach(cleanup);

function agent(id: string, patch: object = {}) {
  return {
    id,
    checkoutId: "c",
    role: "ask",
    state: "exited",
    session: "s1",
    message: "Question " + id,
    reportVersion: 1,
    startedAt: "2026-12-24T10:00:00Z",
    endedAt: "2026-12-24T10:00:12Z",
    ...patch,
  };
}

function setup(records: object[], outputs: Record<string, AgentItem[]>, chatStore = createChatStore()) {
  const read = vi.fn(async (path: string): Promise<unknown> => {
    if (path.startsWith("agents?")) {
      return [...records];
    }
    return outputs[path.split("/")[1]] ?? [];
  });
  const write = vi.fn(async (path: string, _body?: object): Promise<unknown> => (path.endsWith("/questions") ? records[0] : {}));
  const panel = (version?: number) => (
    <ChatPanel
      chatStore={chatStore}
      reportVersion={version}
      read={read}
      write={write}
      path="checkouts/c"
      onClose={vi.fn()}
      onSent={vi.fn()}
    />
  );
  return { read, write, panel, chatStore };
}

it("shows each step and thinking as the runtime announces them", async () => {
  const record = agent("a", { state: "running", endedAt: null });
  const records = [record];
  const outputs: Record<string, AgentItem[]> = { a: [{ kind: "thinking" }] };
  const { panel } = setup(records, outputs);
  render(panel(1));
  expect(await screen.findByText("Thinking…")).toBeDefined();

  outputs.a = [{ kind: "thinking" }, { kind: "tool", tool: "Read", text: "/w/web/src/first-use.tsx" }];
  act(() => announceAgent("a"));
  expect(await screen.findByText("Read first-use.tsx")).toBeDefined();
  // The step under way is what the agent does now.
  expect(screen.queryByText("Thinking…")).toBeNull();

  outputs.a = [...outputs.a, { kind: "thinking" }];
  act(() => announceAgent("a"));
  expect(await screen.findByText("Thinking…")).toBeDefined();

  outputs.a = [...outputs.a, { kind: "text", text: "It comes from **placesOf**." }];
  records[0] = agent("a");
  act(() => announceAgent("a"));
  const worked = await screen.findByRole("button", { name: "Worked for 12 seconds" });
  expect(screen.queryByText("Read first-use.tsx")).toBeNull();
  expect(screen.getByText("placesOf").tagName).toBe("STRONG");
  fireEvent.click(worked);
  expect(screen.getByText("Read first-use.tsx")).toBeDefined();
});

it("keeps asking after a read fails", async () => {
  const records = [agent("a", { state: "running", endedAt: null })];
  const { panel, read } = setup(records, { a: [{ kind: "text", text: "Done." }] });
  const answer = read.getMockImplementation()!;
  let down = false;
  read.mockImplementation(async (path) => {
    if (down) {
      throw new TypeError("Failed to fetch");
    }
    return answer(path);
  });
  render(panel(1));
  await screen.findByText("Done.");
  down = true;
  act(() => announceAgent("a"));
  await screen.findByText("Couldn’t load the reply.");
  down = false;
  await waitFor(() => expect(screen.queryByText("Couldn’t load the reply.")).toBeNull(), { timeout: 4000 });
});

it("brings back the latest conversation about this report version", async () => {
  const records = [
    agent("d", { role: "merge", session: undefined, message: undefined }),
    agent("c", { startedAt: "2026-12-24T10:02:00Z", session: "s2" }),
    agent("b", { startedAt: "2026-12-24T10:01:00Z", session: "s2" }),
    agent("a"),
    agent("z", { startedAt: "2026-12-24T10:03:00Z", session: "s3", reportVersion: 2 }),
  ];
  const { panel, write } = setup(records, { b: [{ kind: "text", text: "First" }], c: [{ kind: "text", text: "Second" }] });
  render(panel(1));
  const first = await screen.findByText("Question b");
  expect(first.compareDocumentPosition(screen.getByText("Question c")) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  expect(screen.queryByText("Question a")).toBeNull();
  expect(screen.queryByText("Question z")).toBeNull();
  fireEvent.change(screen.getByLabelText("Message"), { target: { value: "And then?" } });
  fireEvent.click(screen.getByRole("button", { name: "Send message" }));
  expect(write).toHaveBeenCalledWith("checkouts/c/questions", { message: "And then?", session: "s2" });
});

it("starts a new conversation and does not bring the old one back beside it", async () => {
  const { panel, write, chatStore } = setup([agent("a")], {});
  const { unmount } = render(panel(1));
  await screen.findByText("Question a");
  fireEvent.click(screen.getByRole("button", { name: "New chat" }));
  expect(screen.queryByText("Question a")).toBeNull();
  unmount();
  render(panel(1));
  await act(async () => {});
  expect(chatStore.get("checkouts/c@1").messages).toEqual([]);
  fireEvent.change(screen.getByLabelText("Message"), { target: { value: "Fresh" } });
  fireEvent.click(screen.getByRole("button", { name: "Send message" }));
  expect(write).toHaveBeenCalledWith("checkouts/c/questions", { message: "Fresh", session: "" });
  await waitFor(() => expect(chatStore.get("checkouts/c@1").messages).toHaveLength(1));
});
