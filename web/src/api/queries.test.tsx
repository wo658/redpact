import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it } from "vitest";
import type { Client } from "./client";
import { ClientProvider } from "./provider";
import { liveOptions, useCommitChanges, useFile, useRun, useRunLog, useTree } from "./queries";
import type { FileChange, Run, RuntimeEvent } from "./types";

afterEach(cleanup);

// counting returns a client whose commit calls are counted per key.
function counting() {
  const calls: string[] = [];
  const change: FileChange = { path: "a.ts", status: "modified", old: ["a"], new: ["b"] };
  const client = {
    getCommitChanges: async (repo: string, sha: string) => {
      calls.push(`changes ${repo} ${sha}`);
      return [change];
    },
    getTree: async (repo: string, sha: string) => {
      calls.push(`tree ${repo} ${sha}`);
      return ["a.ts"];
    },
    getFile: async (repo: string, sha: string, path: string) => {
      calls.push(`file ${repo} ${sha} ${path}`);
      if (path === "missing.ts") {
        throw new Error("not_found");
      }
      return ["line"];
    },
    subscribe: () => () => {},
  } as unknown as Client;
  const wrapper = ({ children }: { children: ReactNode }) => <ClientProvider client={client}>{children}</ClientProvider>;
  return { calls, wrapper };
}

describe("commit-pinned queries", () => {
  it("ask once for screens that show the same commit at once", async () => {
    const { calls, wrapper } = counting();
    const { result } = renderHook(() => [useCommitChanges("r1", "abc"), useCommitChanges("r1", "abc")], { wrapper });
    await waitFor(() => expect(result.current[1].data).toHaveLength(1));
    expect(result.current[0].data).toHaveLength(1);
    expect(calls).toEqual(["changes r1 abc"]);
  });

  it("do not ask again when the view comes back to a commit", async () => {
    const { calls, wrapper } = counting();
    const { result, rerender } = renderHook(({ sha }) => useTree("r1", sha), { wrapper, initialProps: { sha: "abc" } });
    await waitFor(() => expect(result.current.data).toEqual(["a.ts"]));
    rerender({ sha: "def" });
    await waitFor(() => expect(calls).toHaveLength(2));

    rerender({ sha: "abc" });
    expect(result.current.data).toEqual(["a.ts"]);
    expect(result.current.loading).toBe(false);
    expect(calls).toEqual(["tree r1 abc", "tree r1 def"]);
  });

  it("report loading, then the error's message", async () => {
    const { wrapper } = counting();
    const { result } = renderHook(() => useFile("r1", "abc", "missing.ts"), { wrapper });
    expect(result.current.loading).toBe(true);
    await waitFor(() => expect(result.current.error).toBe("not_found"));
    expect(result.current.loading).toBe(false);
    expect(result.current.data).toBeUndefined();
  });

  it("keep one cache per client", async () => {
    const a = counting();
    const b = counting();
    const first = renderHook(() => useTree("r1", "abc"), { wrapper: a.wrapper });
    await waitFor(() => expect(first.result.current.data).toBeDefined());
    const second = renderHook(() => useTree("r1", "abc"), { wrapper: b.wrapper });
    await waitFor(() => expect(second.result.current.data).toBeDefined());
    expect(b.calls).toEqual(["tree r1 abc"]);
  });
});

describe("live updates", () => {
  // eventful returns a client that counts run fetches and lets the test send
  // runtime events.
  function eventful() {
    const calls: string[] = [];
    let send: (e: RuntimeEvent) => void = () => {};
    const client = {
      getRun: async (id: string) => {
        calls.push(`run ${id}`);
        return { id } as Run;
      },
      getRunLog: async (runId: string, test: string) => {
        calls.push(`log ${runId} ${test}`);
        return "first\n";
      },
      subscribe: (fn: (e: RuntimeEvent) => void) => {
        send = fn;
        return () => {};
      },
    } as unknown as Client;
    const wrapper = ({ children }: { children: ReactNode }) => <ClientProvider client={client}>{children}</ClientProvider>;
    return { calls, wrapper, send: (e: RuntimeEvent) => act(() => send(e)) };
  }
  const ids = { at: "2026-12-03T00:00:00Z", runId: "r1", checkoutId: "c1" };

  it("refetch a run when one of its tests finishes, and not for other runs", async () => {
    const { calls, wrapper, send } = eventful();
    const { result } = renderHook(() => useRun("r1"), { wrapper });
    await waitFor(() => expect(result.current.data).toBeDefined());

    send({ type: "test.started", ...ids, runId: "r2", test: "unit", command: "go test" });
    send({ type: "test.finished", ...ids, test: "unit", result: "passed" });
    await waitFor(() => expect(calls).toEqual(["run r1", "run r1"]));
  });

  it("add log lines to an open log without asking again", async () => {
    const { calls, wrapper, send } = eventful();
    const { result } = renderHook(() => useRunLog("r1", "unit"), { wrapper });
    await waitFor(() => expect(result.current.data).toBe("first\n"));

    send({ type: "test.log", ...ids, test: "unit", text: "second\nthird\n" });
    await waitFor(() => expect(result.current.data).toBe("first\nsecond\nthird\n"));
    expect(calls).toEqual(["log r1 unit"]);
  });
});

describe("liveOptions", () => {
  it("never refetches a commit, but keeps uncommitted changes fresh", () => {
    expect(liveOptions("abc")).toMatchObject({ revalidateIfStale: false, revalidateOnFocus: false, refreshInterval: 0 });
    expect(liveOptions("wip:co-1")).toMatchObject({ revalidateIfStale: true, revalidateOnFocus: true });
    expect(liveOptions("wip:co-1").refreshInterval).toBeGreaterThan(0);
  });
});
