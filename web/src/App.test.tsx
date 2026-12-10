import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { App } from "./App";
import type { Client } from "./api/client";
import { ClientProvider } from "./api/provider";
import { createMockClient } from "./mock/client";

function mount(client: Client = createMockClient({ stepMs: 200 })) {
  return render(
    // Each step outlasts the pause live updates wait for, so every state shows.
    <ClientProvider client={client}>
      <App />
    </ClientProvider>,
  );
}

const sidebar = () => screen.getByRole("navigation", { name: "Workspace" });

// go opens a page by its URL hash, as a link or the address bar would.
async function go(hash: string) {
  await act(async () => {
    window.location.hash = hash;
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
}

async function openWork(checkout: string, tab: "report" | "tests" | "changes") {
  await go(`#/work/${checkout}/${tab}`);
  return screen.findByRole("tabpanel");
}

describe("App", () => {
  afterEach(async () => {
    cleanup();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    window.location.hash = "";
    document.documentElement.style.fontSize = "";
  });

  it("keeps the report open until the reviewer follows the merge notification", async () => {
    mount();
    await openWork("co-1", "report");
    const reportHash = window.location.hash;
    fireEvent.click(await screen.findByRole("button", { name: /^Merge$/ }));
    const action = await screen.findByRole("link", { name: "View in graph" }, { timeout: 4000 });
    expect(window.location.hash).toBe(reportHash);
    const href = action.getAttribute("href")!;
    await go(href);
    expect(await screen.findByLabelText(`Selected commit ${href.split("/").at(-1)!.slice(0, 7)}`)).toBeTruthy();
  });

  it.each([
    { sample: true, shown: true },
    { sample: false, shown: false },
  ])("says the data is a sample only on mock data (sample: $sample)", async ({ sample, shown }) => {
    render(
      <ClientProvider client={createMockClient()}>
        <App sample={sample} />
      </ClientProvider>,
    );
    await within(sidebar()).findByRole("button", { name: /switch project/ });
    expect(within(sidebar()).queryByText("Sample data") !== null).toBe(shown);
  });

  it("hides the sidebar from its round button and keeps the choice", async () => {
    // Node may lack storage; the choice lives in this one.
    const kept = new Map<string, string>();
    vi.stubGlobal("localStorage", {
      getItem: (key: string) => kept.get(key) ?? null,
      setItem: (key: string, value: string) => kept.set(key, value),
    });
    mount();
    await screen.findByRole("heading", { name: "History" });
    // jsdom has no `inert` property, only the attribute.
    const folded = () => document.getElementById("workspace-sidebar")!.hasAttribute("inert");
    expect(folded()).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "Hide sidebar" }));
    expect(folded()).toBe(true);
    cleanup();
    mount();
    await screen.findByRole("heading", { name: "History" });
    expect(folded()).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Show sidebar" }));
    expect(folded()).toBe(false);
  });

  it("lays out the sidebar: project, pages, then worktree status groups", async () => {
    mount();
    const nav = await screen.findByRole("navigation", { name: "Workspace" });
    const review = await within(nav).findByRole("region", { name: "Needs you" });
    expect(within(review).getByTitle("feat/order-refund").getAttribute("href")).toBe("#/work/co-1/report");
    expect(
      within(nav)
        .getAllByRole("region")
        .map((group) => group.getAttribute("aria-label")),
    ).toEqual(["Needs you", "Blocked", "In progress"]);
    const links = within(nav).getAllByRole("link");
    const setup = within(nav).getByRole("link", { name: /Set up/ });
    expect(links[links.indexOf(setup) + 1]).toBe(within(review).getAllByRole("link")[0]);
    expect(within(nav).queryByRole("link", { name: /Review inbox/i })).toBeNull();
    expect(within(nav).getByRole("link", { name: "History" }).getAttribute("aria-current")).toBe("page");
    expect(within(nav).queryByRole("link", { name: /awaiting review/ })).toBeNull();
    expect(await within(within(nav).getByRole("link", { name: /Infra/ }).parentElement!).findByText("starting")).toBeTruthy();
    // Set up counts the repositories that have no settings yet.
    expect(await within(within(nav).getByRole("link", { name: /Set up/ })).findByText("1 repo")).toBeTruthy();
    // The design's sidebar has no foot: the version is in Settings.
    expect(within(nav).queryByText("v0.1.0")).toBeNull();
  });

  it("switches projects from the top of the sidebar", async () => {
    mount();
    const nav = await screen.findByRole("navigation", { name: "Workspace" });
    const switcher = await within(nav).findByRole("button", { name: /Project Commerce/ });
    expect(switcher.textContent).toContain("3 repositories");
    fireEvent.keyDown(switcher, { key: "Enter" });
    await act(async () => {
      fireEvent.click(await screen.findByRole("menuitem", { name: /Ledger/ }));
    });
    expect(await within(nav).findByRole("button", { name: /Project Ledger/ })).toBeTruthy();
    await waitFor(() => expect(within(nav).queryAllByRole("region")).toHaveLength(0));
    expect(within(nav).queryByRole("link", { name: /awaiting review/ })).toBeNull();
  });

  it("says the runtime is unreachable, and tries again", async () => {
    const client = createMockClient();
    let down = true;
    mount({ ...client, getHealth: () => (down ? Promise.reject(new Error("fetch failed")) : client.getHealth()) });
    expect(await screen.findByRole("heading", { level: 1, name: "Can't reach the Redpact runtime" })).toBeTruthy();
    expect(within(sidebar()).getByText("runtime unreachable")).toBeTruthy();
    expect(within(sidebar()).queryByRole("region", { name: "Needs you" })).toBeNull();
    down = false;
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    });
    expect(await screen.findByRole("heading", { level: 1, name: "History" })).toBeTruthy();
  });

  it("asks for a reload once the runtime runs another build", async () => {
    const client = createMockClient();
    let version = "v0.1.0";
    const reload = vi.fn();
    vi.stubGlobal("location", { ...window.location, reload });
    const getHealth = vi.fn(async () => ({ version }));
    mount({ ...client, getHealth });
    await screen.findByRole("heading", { level: 1, name: "History" });
    await waitFor(() => expect(getHealth).toHaveBeenCalled());
    expect(screen.queryByRole("button", { name: "Reload" })).toBeNull();
    // `redpact update` and the next command restart the runtime; this page
    // still runs the old build's code.
    version = "v0.2.0";
    // Coming back to the tab asks again. SWR asks on focus once five seconds
    // have passed since the page mounted, and two since the last answer.
    await act(() => new Promise((resolve) => setTimeout(resolve, 2100)));
    const now = Date.now();
    vi.spyOn(Date, "now").mockReturnValue(now + 5000);
    window.dispatchEvent(new Event("focus"));
    const notice = await screen.findByRole("status", { name: "Redpact was updated" });
    expect(within(notice).getByText(/v0.2.0/)).toBeTruthy();
    fireEvent.click(within(notice).getByRole("button", { name: "Reload" }));
    expect(reload).toHaveBeenCalled();
  });

  it("opens work from History: the branch, its state, and Report, Tests and Diff tabs", async () => {
    mount();
    expect(await screen.findByRole("heading", { level: 1, name: "History" })).toBeTruthy();
    await go("#/history/commit/a1c4e9f02b7d/worktree/co-1");
    const review = await screen.findByRole("link", { name: "Open the review" });
    await go(review.getAttribute("href")!);
    expect(await screen.findByRole("heading", { level: 1, name: "feat/order-refund" })).toBeTruthy();
    const tabs = within(screen.getByRole("tablist", { name: "Work" })).getAllByRole("tab");
    expect(tabs.map((t) => t.textContent)).toEqual(["Report", "Tests", "Diff+312 −10"]);
    expect(screen.getByRole("tab", { selected: true }).textContent).toBe("Report");
    // Merging starts from the report; there is no Deliver tab.
    expect(screen.queryByRole("tab", { name: /Deliver/ })).toBeNull();
    // No More menu: the branch's own menu moves to the other worktrees and
    // copies its name and the worktree path.
    fireEvent.keyDown(screen.getByRole("button", { name: "feat/order-refund" }), { key: "Enter" });
    const items = (await screen.findAllByRole("menuitem")).map((m) => m.textContent);
    expect(items.slice(-2)).toEqual(["Copy branch name", "Copy worktree path"]);
    expect(items[0]).toBe("feat/order-refund");
  });

  it("shows the last run's new failures in the Tests tab", async () => {
    mount();
    const panel = await openWork("co-2", "tests");
    expect(await screen.findByRole("img", { name: "2 new failures" })).toBeTruthy();
    expect(await within(panel).findByRole("button", { name: "capture_is_idempotent, PaymentClientTest" })).toBeTruthy();
  });

  it("counts a running run's finished tests on the Tests tab", async () => {
    mount();
    await openWork("co-3", "tests");
    expect(await screen.findByLabelText("1 of 2 tests finished")).toBeTruthy();
  });

  it("gives every tab the whole window, so a test's log fills its pane", async () => {
    mount();
    for (const tab of ["changes", "report", "tests"] as const) {
      const page = (await openWork("co-1", tab)).closest(".page")!;
      expect(page.classList.contains("page-wide")).toBe(true);
      expect(page.classList.contains("page-fill")).toBe(true);
    }
  });

  it("shows the branch's changes in Changes as one diff with no @@ headers, with no view to pick", async () => {
    mount();
    const panel = await openWork("co-1", "changes");
    expect(await within(panel).findByRole("tree", { name: "Changed files" })).toBeTruthy();
    expect(within(panel).queryByRole("radiogroup", { name: "View" })).toBeNull();
    // No @@ header: the gutter already numbers the lines.
    expect(within(panel).queryAllByText(/^@@ /)).toEqual([]);
  });

  it("keeps the commit list above the selected commit on wide screens", async () => {
    vi.stubGlobal("matchMedia", () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
    mount();
    await go("#/history/commit");
    expect(await screen.findByRole("heading", { level: 1, name: "History" })).toBeTruthy();
    const commits = await screen.findByRole("list", { name: "Commits" });
    expect(screen.getByRole("separator", { name: "Resize commit list" }).getAttribute("aria-orientation")).toBe("horizontal");
    const row = within(commits).getByRole("button", { name: /Export orders as CSV/ });
    await act(async () => {
      fireEvent.click(row);
    });
    expect(row.getAttribute("aria-pressed")).toBe("true");
    expect((await screen.findByRole("heading", { level: 2, name: "Export orders as CSV" })).tagName).toBe("H2");
    expect(
      within(screen.getByRole("tablist", { name: "Commit" }))
        .getAllByRole("tab")
        .map((t) => t.textContent),
    ).toEqual(["Changes", "File tree", "Commit"]);
    await go("#/history/tree");
    expect(await screen.findByRole("tree", { name: /^Files at / })).toBeTruthy();
  });

  // A narrow window's toolbar counts the work that needs you beside the
  // drawer's button. The words sit apart from the number so a pane too
  // narrow for them keeps the number alone, still named in full.
  it("counts work that needs you in a narrow window's toolbar, its words apart from the number", async () => {
    vi.stubGlobal("matchMedia", () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
    mount();
    await screen.findByRole("heading", { level: 1, name: "History" });
    const count = await waitFor(() => {
      const found = document.querySelector(".ph-text .side-count");
      expect(found).not.toBeNull();
      return found!;
    });
    expect(count.textContent).toMatch(/^\d+ need you$/);
    expect(count.querySelector(".side-count-label")?.textContent).toBe(" need you");
  });

  it("says when no agent works in a repository yet", async () => {
    const client = createMockClient({ stepMs: 200 });
    const graph = client.getRepoGraph;
    client.getRepoGraph = async (repoId) => {
      const g = await graph(repoId);
      return g.repo === "billing-api" ? { ...g, commits: [], branches: [] } : g;
    };
    mount(client);
    await go("#/history/commit");
    const picker = await screen.findByRole("group", { name: "Repository" });
    await act(async () => {
      fireEvent.click(within(picker).getByRole("button", { name: "billing-api" }));
    });
    expect(await screen.findByRole("heading", { name: "No agent works in billing-api yet" })).toBeTruthy();
  });

  // As a Mac app's Settings…: in the app's menu, the project menu here,
  // and on ⌘, from anywhere; a window over the current screen, not a page.
  it("opens settings over the current screen from the project menu and with ⌘,", async () => {
    mount();
    await go("#/history/changes");
    const switcher = await within(sidebar()).findByRole("button", { name: /switch project/ });
    expect(within(sidebar()).queryByRole("link", { name: "Settings" })).toBeNull();
    fireEvent.keyDown(switcher, { key: "Enter" });
    const item = await screen.findByRole("menuitem", { name: /Settings…/ });
    expect(item.textContent).toContain("⌘,");
    await act(async () => {
      fireEvent.click(item);
    });
    const win = await screen.findByRole("dialog", { name: "Settings" });
    expect(window.location.hash).toBe("#/history/changes");
    expect(screen.getByRole("heading", { level: 1, name: "History" })).toBeTruthy();
    fireEvent.keyDown(win, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Settings" })).toBeNull());
    await act(async () => {
      fireEvent.keyDown(window, { key: ",", metaKey: true });
    });
    expect(await screen.findByRole("dialog", { name: "Settings" })).toBeTruthy();
    // Following a link out of Settings closes it.
    await go("#/infra/services");
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Settings" })).toBeNull());
  });

  it("sets the text size in settings", async () => {
    mount();
    await within(sidebar()).findByRole("button", { name: /switch project/ });
    await act(async () => {
      fireEvent.keyDown(window, { key: ",", metaKey: true });
    });
    const win = await screen.findByRole("dialog", { name: "Settings" });
    fireEvent.click(within(win).getByRole("button", { name: "This browser" }));
    const size = within(win).getByRole("button", { name: "Text size: 100%" });
    fireEvent.keyDown(size, { key: "Enter" });
    await act(async () => {
      fireEvent.click(await screen.findByRole("menuitemradio", { name: "113%" }));
    });
    expect(document.documentElement.style.fontSize).toBe("18px");
    fireEvent.click(within(win).getByRole("button", { name: "Agents" }));
    expect(
      within(await screen.findByRole("listitem", { name: "Codex" })).getByText(
        "codex plugin marketplace add wo658/redpact && codex plugin add redpact@redpact",
      ),
    ).toBeTruthy();
  });

  it("shows Infra's services and the agents' runs", async () => {
    mount();
    await go("#/infra/services");
    expect(await screen.findByRole("heading", { level: 1, name: "Infra" })).toBeTruthy();
    expect(await screen.findByText("postgres")).toBeTruthy();
    // An old link to a removed Agents tab still opens the page.
    await go("#/agents/skills");
    expect(await screen.findByRole("heading", { level: 1, name: "Agents" })).toBeTruthy();
    expect(await screen.findByRole("list", { name: "Agents Redpact started" })).toBeTruthy();
    await go("#/setup");
    expect(await screen.findByRole("heading", { level: 1, name: /^Set up/ })).toBeTruthy();
  });

  it("keeps Set up in the centred column, as a conversation gains nothing from width", async () => {
    mount();
    await go("#/setup");
    const page = (await screen.findByRole("heading", { level: 1, name: /^Set up/ })).closest(".page")!;
    expect(page.classList.contains("page-wide")).toBe(false);
    expect(page.classList.contains("page-fill")).toBe(true);
  });
});
