import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { App } from "./App";
import { ApiError, type Client } from "./api/client";
import { ClientProvider } from "./api/provider";
import { createMockClient } from "./mock/client";

// The work header and the Report tab, clicked through against the mock
// runtime: each seeded branch stands in one of the states a person meets.

function mount(client: Client = createMockClient({ stepMs: 50 })) {
  return render(
    <ClientProvider client={client}>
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

async function openReport(branch: string) {
  const client = createMockClient();
  const { projects } = await client.listProjects();
  const { rows } = await client.getInbox(projects[0].id);
  const checkout = rows.find((row) => row.branch === branch)!;
  await go(`#/work/${checkout.checkoutId}/report`);
  await screen.findByRole("heading", { level: 1, name: branch });
  return screen.findByRole("tabpanel");
}

// The header's buttons in order, by name; More actions is always last.
async function headerButtons(primary: string) {
  await screen.findByRole("button", { name: primary });
  const actions = screen.getByRole("button", { name: "More actions" }).closest(".ph-actions") as HTMLElement;
  return within(actions)
    .getAllByRole("button")
    .map((b) => b.getAttribute("aria-label") ?? b.textContent);
}

// stopOnConflicts unticks the delivery menu's auto-resolve option, then
// merges.
async function stopOnConflicts() {
  fireEvent.keyDown(await screen.findByRole("button", { name: "Delivery options" }), { key: "Enter" });
  const option = await screen.findByRole("menuitemcheckbox", { name: "Resolve merge conflicts automatically" });
  expect(option.getAttribute("aria-checked")).toBe("true");
  fireEvent.click(option);
  fireEvent.keyDown(option, { key: "Escape" });
  await act(async () => {
    fireEvent.click(await screen.findByRole("button", { name: "Merge" }));
  });
}

async function moreActions() {
  fireEvent.keyDown(screen.getByRole("button", { name: "More actions" }), { key: "Enter" });
  return (await screen.findAllByRole("menuitem")).map((m) => m.textContent);
}

describe("work header and report", () => {
  afterEach(() => {
    cleanup();
    window.location.hash = "";
  });

  it("shows a ready report: Merge, Fix, the summary as a page and the Ask panel", async () => {
    mount();
    const panel = await openReport("feat/order-refund");
    expect(await headerButtons("Merge")).toEqual(["Fix", "Merge", "Delivery options", "More actions"]);
    const report = within(panel).getByRole("region", { name: "Report, version 1" });
    // An HTML summary is its own page: it runs its scripts in a frame with an
    // origin of its own, and gets the work's changed files.
    const page = within(report).getByTitle("Report") as HTMLIFrameElement;
    expect(page.getAttribute("sandbox")).toBe("allow-scripts");
    expect(page.srcdoc).toContain("Support can refund part of an order");
    expect(page.srcdoc).toContain("src/orders/RefundService.kt");
    expect(screen.getByText("v1")).toBeTruthy();
    // One version: nothing to switch between, and no dates in the bar.
    expect(within(report).queryByRole("button", { name: /Report version/ })).toBeNull();
    expect(within(report).queryByText(/Submitted/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Ask" }));
    const ask = within(panel).getByRole("region", { name: "Ask" });
    expect(within(ask).getByRole("textbox", { name: "Question" })).toBeTruthy();
    expect(await moreActions()).toEqual(["Copy branch name", "Copy worktree path"]);
  });

  it("keeps Ask open when switching from the report to changes and tests", async () => {
    mount();
    await openReport("feat/order-refund");
    fireEvent.click(screen.getByRole("button", { name: "Ask" }));
    for (const name of [/Changes/, /Tests/]) {
      await go(screen.getByRole("tab", { name }).getAttribute("href")!);
      expect(screen.getByRole("button", { name: "Ask" }).getAttribute("aria-pressed")).toBe("true");
      expect(within(screen.getByRole("tabpanel")).getByRole("region", { name: "Ask" })).toBeTruthy();
    }
  });

  it("opens what the report's page asks for, and only from that page", async () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    mount();
    const panel = await openReport("feat/order-refund");
    const page = within(panel).getByTitle("Report") as HTMLIFrameElement;
    const send = async (data: unknown, source: Window | null) => {
      await act(async () => {
        window.dispatchEvent(new MessageEvent("message", { data, source }));
      });
    };
    await send({ redpact: "open-link", url: "javascript:alert(1)" }, page.contentWindow);
    await send({ redpact: "open-link", url: "https://example.com/spec" }, page.contentWindow);
    expect(open.mock.calls).toEqual([["https://example.com/spec", "_blank", "noopener,noreferrer"]]);
    await send({ redpact: "open-file", path: "src/orders/RefundService.kt" }, window);
    expect(window.location.hash).toMatch(/\/report$/);
    await send({ redpact: "open-file", path: "src/orders/RefundService.kt" }, page.contentWindow);
    expect(window.location.hash).toMatch(/\/changes\/src%2Forders%2FRefundService\.kt$/);
    open.mockRestore();
  });

  it("merges the version it shows in one click", async () => {
    const client = createMockClient({ stepMs: 50 });
    const deliver = vi.spyOn(client, "deliver");
    mount(client);
    await openReport("feat/order-refund");
    expect(screen.getByRole("button", { name: "Merge" }).title).toBe("Merge v1 into main");
    await act(async () => {
      fireEvent.click(await screen.findByRole("button", { name: "Merge" }));
    });
    await waitFor(() => expect(deliver).toHaveBeenCalledWith(expect.any(String), 1, "merge", "main", true));
  });

  it("picks a report version from a dropdown that says when each came in", async () => {
    mount();
    const panel = await openReport("fix/payment-timeout");
    const picker = await screen.findByRole("button", { name: /Report version/ });
    expect(screen.queryByRole("button", { name: /expand.*report/i })).toBeNull();
    expect(screen.queryByText(/^Since v1:/)).toBeNull();
    expect(picker.textContent).toContain("v2");
    // The latest version is Markdown, drawn as a page in a frame in its format;
    // only its format is on record, so an earlier version shows as text.
    const latest = (within(within(panel).getByRole("region", { name: "Report, version 2" })).getByTitle("Report") as HTMLIFrameElement)
      .srcdoc;
    expect(latest).toContain("Raises the payment client timeout");
    expect(latest).toContain("charges B");
    fireEvent.pointerDown(picker, { button: 0, pointerType: "mouse" });
    const options = await screen.findAllByRole("option");
    expect(options.map((o) => o.textContent)).toEqual([expect.stringMatching(/^v2 · latest/), expect.stringMatching(/^v1/)]);
    await act(async () => {
      fireEvent.pointerUp(options[1], { button: 0, pointerType: "mouse" });
    });
    const report = within(panel).getByRole("region", { name: "Report, version 1" });
    const text = report.querySelector(".report-text")?.textContent ?? "";
    expect(text).toContain("Raises the payment client timeout from 5 s to 10 s and retries a capture once when the gateway answers 504.");
    expect(text).not.toContain("charges B");
  });

  it("asks for changes in a dialog, and sends nothing while it is empty", async () => {
    mount();
    await openReport("feat/order-refund");
    fireEvent.click(await screen.findByRole("button", { name: "Fix" }));
    const dialog = await screen.findByRole("dialog", { name: "Request changes" });
    const send = within(dialog).getByRole("button", { name: "Send" }) as HTMLButtonElement;
    expect(send.disabled).toBe(true);
    fireEvent.change(within(dialog).getByRole("textbox", { name: /What should change/ }), {
      target: { value: "Cover refunds over the captured amount." },
    });
    await act(async () => {
      fireEvent.click(send);
    });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    const open = await within(await screen.findByRole("region", { name: "Notifications" })).findByRole("list", {
      name: "Open change requests",
    });
    expect(within(open).getByText("Cover refunds over the captured amount.")).toBeTruthy();
    // A draft waits for the agent: nothing to merge.
    await waitFor(() => expect(screen.queryByRole("button", { name: "Merge" })).toBeNull());
  });

  it("closes the dialog on Escape and on Cancel", async () => {
    mount();
    await openReport("feat/order-refund");
    fireEvent.click(await screen.findByRole("button", { name: "Fix" }));
    fireEvent.keyDown(await screen.findByRole("dialog"), { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Fix" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("says in plain words why the runtime refused a merge, and offers it again", async () => {
    const client = createMockClient();
    mount({ ...client, deliver: async () => Promise.reject(new ApiError("version_mismatch", 409)) });
    await openReport("feat/order-refund");
    await act(async () => {
      fireEvent.click(await screen.findByRole("button", { name: "Merge" }));
    });
    expect((await screen.findByRole("alert")).textContent).toBe("The agent submitted a newer summary. Read it, then merge.");
    expect(await screen.findByRole("button", { name: "Merge" })).toBeTruthy();
  });

  it("shows a restarting runtime as a notice, not an error, and offers the merge again", async () => {
    const client = createMockClient();
    mount({ ...client, deliver: async () => Promise.reject(new ApiError("shutting_down", 503)) });
    await openReport("feat/order-refund");
    await act(async () => {
      fireEvent.click(await screen.findByRole("button", { name: "Merge" }));
    });
    expect((await screen.findByText(/Redpact is restarting/)).closest('[role="status"]')).not.toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(await screen.findByRole("button", { name: "Merge" })).toBeTruthy();
  });

  it("offers a fix for blocked work, built from its failed cases, and Merge anyway in the menu", async () => {
    const client = createMockClient();
    const requestChanges = vi.spyOn(client, "requestChanges");
    mount(client);
    await openReport("fix/payment-timeout");
    expect(await headerButtons("Fix")).toEqual(["Rerun", "Fix", "More actions"]);
    expect(await moreActions()).toEqual(["Merge anyway", "Copy branch name", "Copy worktree path"]);
    fireEvent.keyDown(screen.getByRole("menu"), { key: "Escape" });

    fireEvent.click(screen.getByRole("button", { name: "Fix" }));
    const dialog = await screen.findByRole("dialog", { name: "Request a fix" });
    const cases = within(dialog).getAllByRole("checkbox");
    expect(cases.map((c) => c.getAttribute("aria-checked") ?? String((c as HTMLInputElement).checked))).toEqual(["true", "true"]);
    expect(within(dialog).getByText("PaymentClientTest > capture_is_idempotent")).toBeTruthy();
    fireEvent.click(cases[0]);
    await act(async () => {
      fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    });
    const runId = (await client.getRun((await client.getReport(requestChanges.mock.calls[0][0])).facts.runId!)).id;
    expect(requestChanges).toHaveBeenCalledWith(expect.any(String), "", { run: runId, test: "api", cases: [1] });
  });

  it("merges blocked work anyway from the menu, with the merge agent resolving conflicts", async () => {
    const client = createMockClient({ stepMs: 50 });
    const deliver = vi.spyOn(client, "deliver");
    mount(client);
    await openReport("chore/upgrade-spring");
    expect(await moreActions()).toEqual(["Merge anyway", "Copy branch name", "Copy worktree path"]);
    await act(async () => {
      fireEvent.click(await screen.findByRole("menuitem", { name: "Merge anyway" }));
    });
    expect(deliver).toHaveBeenCalledWith(expect.any(String), 1, "merge", "main", true);
  });

  it("stops a merge on a conflict on request", async () => {
    const client = createMockClient({ stepMs: 50 });
    const deliver = vi.spyOn(client, "deliver");
    mount(client);
    await openReport("feat/order-refund");
    await stopOnConflicts();
    expect(deliver).toHaveBeenCalledWith(expect.any(String), 1, "merge", "main", false);
  });

  it("shows where a merge stands, and the change request a conflict leaves", async () => {
    // Each step outlasts the pause live updates wait for, so every state shows.
    const client = createMockClient({ stepMs: 300 });
    mount(client);
    await openReport("chore/upgrade-spring");
    // Its verdict is blocked, so the header offers no delivery menu: ask the
    // runtime directly, stopping on conflicts.
    const id = (await client.listCheckouts()).find((c) => c.branch === "chore/upgrade-spring")!.id;
    await act(async () => {
      await client.deliver(id, 1, "merge", "main", false);
    });
    expect(
      await within(await screen.findByRole("region", { name: "Notifications" })).findByText(
        /Merging chore\/upgrade-spring into main/,
        undefined,
        { timeout: 3000 },
      ),
    ).toBeTruthy();
    expect(
      await within(await screen.findByRole("region", { name: "Notifications" })).findByText(/conflicts in 2 files/, undefined, {
        timeout: 3000,
      }),
    ).toBeTruthy();
    const open = await within(await screen.findByRole("region", { name: "Notifications" })).findByRole("list", {
      name: "Open change requests",
    });
    expect(within(open).getByText(/build.gradle.kts/)).toBeTruthy();
    expect(within(open).getByText("From Redpact")).toBeTruthy();
    // The failure stands for this code, so the merge can be asked for again.
    expect(await screen.findByRole("button", { name: "Merge" })).toBeTruthy();
  });

  it("opens a pull request after asking once to push, and links it", async () => {
    // Each step outlasts the pause live updates wait for, so the link shows.
    const client = createMockClient({ stepMs: 300 });
    const deliver = vi.spyOn(client, "deliver");
    mount(client);
    await openReport("refactor/user-repository");
    fireEvent.keyDown(await screen.findByRole("button", { name: "Delivery options" }), { key: "Enter" });
    fireEvent.click(await screen.findByRole("menuitemradio", { name: "Open a pull request into origin/main" }));
    fireEvent.click(await screen.findByRole("button", { name: "Open PR" }));
    // Pushing publishes the branch: the first time, nothing is sent before a yes.
    const dialog = await screen.findByRole("dialog", { name: "Push to origin?" });
    expect(within(dialog).getByText("git@github.com:acme/shop.git")).toBeTruthy();
    expect(deliver).not.toHaveBeenCalled();
    await act(async () => {
      fireEvent.click(within(dialog).getByRole("button", { name: "Push and open the pull request" }));
    });
    expect(deliver).toHaveBeenCalledWith(expect.any(String), 1, "pr", "main", false, "git@github.com:acme/shop.git");
    const link = await within(await screen.findByRole("region", { name: "Notifications" })).findByRole(
      "link",
      { name: /github\.com\/acme\/shop\/pull/ },
      { timeout: 3000 },
    );
    expect(link.getAttribute("target")).toBe("_blank");
  });

  it("offers Merge on work in review whose base moved, naming the version in its tooltip", async () => {
    mount();
    await openReport("refactor/user-repository");
    expect(await headerButtons("Merge")).toEqual(["Fix", "Merge", "Delivery options", "More actions"]);
    expect(screen.getByRole("button", { name: "Merge" }).title).toBe("Merge v1 into main");
  });

  it("shows no report yet, with only More actions, while the agent has not reported", async () => {
    // Every sample worktree has reported, so this one is made not to have.
    const client = createMockClient({ stepMs: 50 });
    const getReport = client.getReport;
    mount({
      ...client,
      getReport: async (id) => ({ ...(await getReport(id)), version: 0, state: "draft", summary: null, changeRequests: [] }),
    });
    const panel = await openReport("feat/search-index");
    expect(await within(panel).findByText("No report yet")).toBeTruthy();
    expect(within(panel).queryByRole("region", { name: "Ask" })).toBeNull();
    const actions = screen.getByRole("button", { name: "More actions" }).closest(".ph-actions") as HTMLElement;
    expect(
      within(actions)
        .getAllByRole("button")
        .map((b) => b.getAttribute("aria-label") ?? b.textContent),
    ).toEqual(["More actions"]);
  });

  it("says when the report did not load and tries again, with only More actions", async () => {
    const client = createMockClient();
    let fail = true;
    const getReport = client.getReport;
    mount({ ...client, getReport: (id) => (fail ? Promise.reject(new ApiError("internal", 500)) : getReport(id)) });
    const panel = await openReport("feat/order-refund");
    expect(await within(panel).findByText("The report didn't load")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Ask" }).hasAttribute("disabled")).toBe(true);
    const actions = screen.getByRole("button", { name: "More actions" }).closest(".ph-actions") as HTMLElement;
    expect(within(actions).getAllByRole("button")).toHaveLength(1);
    fail = false;
    await act(async () => {
      fireEvent.click(within(panel).getByRole("button", { name: "Try again" }));
    });
    expect(await screen.findByRole("button", { name: "Merge" })).toBeTruthy();
  });

  it("asks the agent, shows the files it read, and turns an answer into a change request", async () => {
    mount(createMockClient({ stepMs: 20 }));
    const panel = await openReport("feat/order-refund");
    fireEvent.click(screen.getByRole("button", { name: "Ask" }));
    const ask = within(panel).getByRole("region", { name: "Ask" });
    fireEvent.change(within(ask).getByRole("textbox", { name: "Question" }), { target: { value: "Does it cover chargebacks?" } });
    await act(async () => {
      fireEvent.click(within(ask).getByRole("button", { name: "Send" }));
    });
    // The conversation is a log that follows its newest message.
    const log = within(ask).getByRole("log", { name: "Conversation" });
    expect(await within(log).findByText("Does it cover chargebacks?")).toBeTruthy();
    // The mock seeds an earlier conversation on this work, so wait for the new
    // answer and use its button.
    const answer = (await within(ask).findByText(/demo runtime/, {}, { timeout: 3000 })).closest("article") as HTMLElement;
    // The Redpact mark marks the agent's side of the conversation.
    expect(answer.querySelector("svg.ask-avatar")).toBeTruthy();
    // The answer is Markdown: the branch shows as code.
    expect(within(answer).getByText("feat/order-refund").tagName).toBe("CODE");
    // What the agent used folds away once it has answered.
    const useAnswer = await within(answer).findByRole("button", { name: "Use as change request" });
    const used = within(answer).getByText("Used 2 tools").closest("details") as HTMLDetailsElement;
    expect(used.open).toBe(false);
    fireEvent.click(within(used).getByText("Used 2 tools"));
    expect(used.open).toBe(true);
    const read = within(answer).getByRole("list", { name: "What the agent used" });
    expect(
      within(read)
        .getByText(/README\.md$/)
        .closest("li")
        ?.querySelector("img.mi"),
    ).toBeTruthy();
    fireEvent.click(useAnswer);
    const dialog = await screen.findByRole("dialog", { name: "Request changes" });
    expect((within(dialog).getByRole("textbox", { name: /What should change/ }) as HTMLTextAreaElement).value).toMatch(/demo runtime/);
    // A new conversation clears the panel.
    fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
    fireEvent.click(within(ask).getByRole("button", { name: "New conversation" }));
    expect(within(ask).queryByText("Does it cover chargebacks?")).toBeNull();
    expect(within(ask).getByText("Ask about this report")).toBeTruthy();
  });
});
