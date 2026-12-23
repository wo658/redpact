import { useEffect, useState } from "react";
import type { Health } from "@/api/generated/api";
import { announceAgent } from "./agent-events";
export type Read = (path: string, signal: AbortSignal) => Promise<unknown>;
export async function readApi(path: string, signal: AbortSignal) {
  const response = await fetch("/api/v1/" + path, { signal });
  if (!response.ok) {
    throw Object.assign(new Error("Request failed"), { status: response.status });
  }
  return response.headers.get("content-type")?.startsWith("text/plain") ? response.text() : response.json();
}

// imageUrl is where the runtime serves a picture of a repository.
export function imageUrl(repoId: string, blob: string) {
  return "/api/v1/repos/" + encodeURIComponent(repoId) + "/images/" + encodeURIComponent(blob);
}

// A runtime that is restarting refuses connections or answers 5xx; any other
// refusal is about the resource itself.
function unreachable(error: unknown) {
  const status = (error as { status?: number } | undefined)?.status;
  return status === undefined || status >= 500;
}

// useResource keeps the last answer beside failed while the runtime cannot be
// reached, so a restart does not empty the screen.
export function useResource<T>(read: Read, path: string, revision: number) {
  const [state, setState] = useState<{ path: string; revision: number; data?: T; failed?: boolean }>();
  useEffect(() => {
    if (!path) {
      return;
    }
    const controller = new AbortController();
    const { signal } = controller;
    read(path, signal).then(
      (data) => {
        if (!signal.aborted) {
          setState({ path, revision, data: data as T });
        }
      },
      (error: unknown) => {
        if (!signal.aborted) {
          setState((last) => ({ path, revision, failed: true, data: last?.path === path && unreachable(error) ? last.data : undefined }));
        }
      },
    );
    return () => controller.abort();
  }, [read, path, revision]);
  if (!path || state?.path !== path) {
    return { loading: !!path, data: undefined, failed: false };
  }
  return { ...state, loading: state.revision !== revision };
}

// A body is sent with POST unless method says otherwise; no body deletes.
export type Write = (path: string, body?: object, method?: "PUT" | "PATCH") => Promise<unknown>;
export async function writeApi(path: string, body?: object, method?: "PUT" | "PATCH") {
  const response = await fetch("/api/v1/" + path, {
    method: method ?? (body ? "POST" : "DELETE"),
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!response.ok) {
    const answer = (await response.json().catch(() => undefined)) as { error?: { code?: string } } | undefined;
    throw Object.assign(new Error("Request failed"), { status: response.status, code: answer?.error?.code });
  }
  return response.json();
}

// errorCode is the runtime's code for a refused write, when it sent one.
export function errorCode(error: unknown) {
  return (error as { code?: string } | undefined)?.code ?? "";
}

const inboxEvents = new Set([
  "checkout.changed",
  "run.queued",
  "run.started",
  "run.finished",
  "merge.state",
  "report.updated",
  "agent.started",
  "agent.finished",
  "stack.changed",
  "diagram.updated",
]);

// watchInbox calls refresh when something changed or the runtime came back, and
// onReplaced when the one that came back is another version.
export function watchInbox(refresh: () => void, onReplaced: () => void) {
  let version: string | undefined;
  let connected = false;
  let closed = false;
  async function onOpen() {
    if (connected) {
      // Events sent while the stream was down are lost with the old runtime.
      refresh();
      announceAgent();
    }
    connected = true;
    const health = (await readApi("runtime", new AbortController().signal).catch(() => undefined)) as Health | undefined;
    if (closed || !health?.version) {
      return;
    }
    if (version && version !== health.version) {
      onReplaced();
    }
    version = health.version;
  }
  let timer: number | undefined;
  function schedule() {
    if (document.hidden || timer !== undefined) {
      return;
    }
    timer = window.setTimeout(() => {
      timer = undefined;
      refresh();
    }, 250);
  }
  const stream = typeof EventSource === "undefined" ? null : new EventSource("/api/v1/events");
  if (stream) {
    stream.addEventListener("open", () => void onOpen());
    stream.addEventListener("message", (event) => {
      const { type, agentId } = JSON.parse(event.data) as { type: string; agentId?: string };
      if (agentId) {
        announceAgent(agentId);
      }
      if (inboxEvents.has(type)) {
        schedule();
      }
    });
  }
  // Git watchers can miss changes on remote filesystems.
  const fallback = window.setInterval(schedule, 60000);
  window.addEventListener("focus", schedule);
  document.addEventListener("visibilitychange", schedule);
  return () => {
    closed = true;
    stream?.close();
    clearInterval(fallback);
    clearTimeout(timer);
    window.removeEventListener("focus", schedule);
    document.removeEventListener("visibilitychange", schedule);
  };
}
