import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { App } from "./App";
import { ClientProvider } from "./api/provider";
import { createMockClient } from "./mock/client";

// The Set up page against the mock runtime (decision 0021): web has no
// settings, and the mock agent's first proposal fails its check.

function mount() {
  return render(
    <ClientProvider client={createMockClient({ stepMs: 20 })}>
      <App />
    </ClientProvider>,
  );
}

async function go(hash: string) {
  await act(async () => {
    window.location.hash = hash;
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
}

async function ask(panel: HTMLElement, text: string) {
  fireEvent.change(within(panel).getByRole("textbox", { name: "Message" }), { target: { value: text } });
  await act(async () => {
    fireEvent.click(within(panel).getByRole("button", { name: "Send" }));
  });
}

describe("set up", () => {
  afterEach(() => {
    cleanup();
    window.location.hash = "";
  });

  it("lists the repositories and opens the first without settings", async () => {
    mount();
    await go("#/setup");
    const repos = await screen.findByRole("region", { name: "Repositories" });
    await waitFor(() => expect(within(repos).getAllByRole("link")).toHaveLength(2));
    const rows = within(repos)
      .getAllByRole("link")
      .map((l) => l.textContent);
    expect(rows).toEqual(["shop-apiHas settingsfeat/order-refund", "webNo settingsmain"]);
    // A repository the runtime knows no worktree of cannot be set up here yet.
    expect(repos.textContent).toContain("billing-apiHas settingsNo worktree yet");
    expect(within(repos).getByRole("link", { current: true }).textContent).toContain("web");
    expect(await screen.findByRole("heading", { level: 1, name: "Set up / web" })).toBeTruthy();
    // Suggested questions fill the box.
    fireEvent.click(screen.getByRole("button", { name: "Set web up so its tests run under Redpact" }));
    expect((screen.getByRole("textbox", { name: "Message" }) as HTMLTextAreaElement).value).toBe(
      "Set web up so its tests run under Redpact",
    );
  });

  it("checks a proposal, sends a failed check back, and applies the next one", async () => {
    mount();
    await go("#/setup");
    const panel = await screen.findByRole("region", { name: "web" });
    await ask(panel, "Set web up so its tests run under Redpact.");
    const first = await within(panel).findByRole("region", { name: "Proposal 1" }, { timeout: 3000 });
    expect(within(first).getByText("New file")).toBeTruthy();
    expect(within(panel).getByRole("list", { name: "What the agent read" }).textContent).toContain("playwright.config.ts");

    await act(async () => {
      fireEvent.click(within(first).getByRole("button", { name: "Check" }));
    });
    const result = await within(panel).findByRole("region", { name: "Check of proposal 1" }, { timeout: 3000 });
    expect(within(result).getByText("Failing")).toBeTruthy();
    expect(within(result).getByRole("img", { name: "Failed" })).toBeTruthy();
    expect(within(result).getByText(/ERR_CONNECTION_REFUSED/)).toBeTruthy();
    const apply = within(result).getByRole("button", { name: "Apply" }) as HTMLButtonElement;
    expect(apply.disabled).toBe(true);
    fireEvent.click(within(result).getByRole("checkbox", { name: "Keep the failing test" }));
    expect(apply.disabled).toBe(false);

    const sendBack = within(result).getByRole("button", { name: "Send result to agent" }) as HTMLButtonElement;
    await waitFor(() => expect(sendBack.disabled).toBe(false));
    await act(async () => {
      fireEvent.click(sendBack);
    });
    const second = await within(panel).findByRole("region", { name: "Proposal 2" }, { timeout: 3000 });
    await act(async () => {
      fireEvent.click(within(second).getByRole("button", { name: "Check" }));
    });
    const passed = await within(panel).findByRole("region", { name: "Check of proposal 2" }, { timeout: 3000 });
    expect(within(passed).getByText("Passed")).toBeTruthy();
    await act(async () => {
      fireEvent.click(within(passed).getByRole("button", { name: "Apply" }));
    });
    expect(
      (await within(await screen.findByRole("region", { name: "Notifications" })).findByRole("status", { name: /Settings written to web/ }))
        .textContent,
    ).toMatch(/not committed yet/);
    const repos = screen.getByRole("region", { name: "Repositories" });
    await waitFor(() => expect(within(repos).getByRole("link", { current: true }).textContent).toContain("Has settings"));
    // web now has settings, and the page stays on it with what was written.
    expect(within(repos).getByRole("link", { current: true }).textContent).toContain("web");
    expect(screen.getByRole("status", { name: /Settings written to web/ })).toBeTruthy();
  });

  it("asks before replacing settings a repository already has", async () => {
    mount();
    const repos = await (async () => {
      await go("#/setup");
      return screen.findByRole("region", { name: "Repositories" });
    })();
    const shop = await within(repos).findByRole("link", { name: /shop-api/ });
    await go(shop.getAttribute("href")!);
    const panel = await screen.findByRole("region", { name: "shop-api" });
    await ask(panel, "Add a lint test");
    const proposal = await within(panel).findByRole("region", { name: "Proposal 1" }, { timeout: 3000 });
    expect(within(proposal).getByText("Replaces settings")).toBeTruthy();
  });
});
