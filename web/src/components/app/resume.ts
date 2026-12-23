import { useEffect } from "react";
import type { Navigation, Scope } from "./navigation";
import type { Chats } from "./chat-panel";

// When the runtime is replaced by another build, the open page loads the UI
// that came with it. What a person was looking at crosses over in
// sessionStorage, which only this tab reads.
const key = "redpact.resume";

export interface Resume {
  projectId: string;
  repoId: string;
  page: Navigation["page"];
  checkout: string;
  filter: Scope;
  tab: string;
  chat: boolean;
  chats: Chats;
}

// browser is apart so tests can see a reload.
export const browser = { reload: () => window.location.reload() };

// takeResume reads what the last page left, once: a reload a person asks for
// starts afresh.
export function takeResume(): Resume | undefined {
  try {
    const saved = sessionStorage.getItem(key);
    sessionStorage.removeItem(key);
    return saved ? (JSON.parse(saved) as Resume) : undefined;
  } catch {
    return undefined;
  }
}

let holds = 0;

// useHold keeps the page from being replaced while active, for text or a
// request that a new page would lose.
export function useHold(active: boolean) {
  useEffect(() => {
    if (!active) {
      return;
    }
    holds++;
    return () => {
      holds--;
    };
  }, [active]);
}

function inUse() {
  const field = document.activeElement;
  const typing = (field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement) && field.value !== "";
  return (
    holds > 0 || typing || !!document.fullscreenElement || !!document.querySelector('[role="dialog"],[role="alertdialog"],[role="menu"]')
  );
}

// reloadWhenIdle loads the new page once nobody is in the middle of
// something, and returns a function that gives up.
export function reloadWhenIdle(resume: () => Resume) {
  let timer: number | undefined;
  function attempt() {
    if (inUse()) {
      timer = window.setTimeout(attempt, 1000);
      return;
    }
    try {
      sessionStorage.setItem(key, JSON.stringify(resume()));
    } catch {
      // Without storage the new page opens on the first worktree.
    }
    browser.reload();
  }
  attempt();
  return () => window.clearTimeout(timer);
}
