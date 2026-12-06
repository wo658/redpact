import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, type Client } from "../../api/client";
import { ClientProvider } from "../../api/provider";
import { createMockClient } from "../../mock/client";
import { mockProjects } from "../../mock/projects";
import type { AgentsTab } from "../../model/route";
import { AgentsPage } from "./AgentsPage";

const commerce = mockProjects[0];

function mount(tab: AgentsTab, client: Client = createMockClient()) {
  render(
    <ClientProvider client={client}>
      <AgentsPage project={commerce} tab={tab} />
    </ClientProvider>,
  );
  return client;
}

const rowOf = async (name: RegExp) => (await screen.findByRole("button", { name })).closest("tr")!;

describe("AgentsPage", () => {
  afterEach(() => cleanup());

  describe("Runs", () => {
    it("lists the agents Redpact started, newest first, with their state", async () => {
      mount("runs");
      const table = await screen.findByRole("table", { name: "Agents Redpact started" });
      await within(table).findByText("feat/coupon-api");
      const rows = within(table).getAllByRole("row").slice(1);
      expect(rows.map((r) => within(r).getAllByRole("cell")[1].textContent)).toEqual([
        "feat/coupon-api",
        "feat/order-refund v1",
        "chore/upgrade-spring",
      ]);
      expect(within(rows[0]).getByText("Running")).toBeTruthy();
      expect(within(rows[1]).getByText("Exited")).toBeTruthy();
      expect(within(rows[2]).getByText("Not signed in")).toBeTruthy();
      expect(within(rows[2]).getByText("Sign in with claude, or store a setup token")).toBeTruthy();
    });

    it("shows the picked agent's output, and stops a running one", async () => {
      mount("runs");
      const log = await screen.findByLabelText("Output of the merge agent for feat/coupon-api");
      expect(await within(log).findByText(/Bash git show :2:src\/orders\/CheckoutService.kt/)).toBeTruthy();
      expect(screen.getByText(/^Stops by /)).toBeTruthy();

      fireEvent.click(await screen.findByRole("button", { name: "Show the ask agent for feat/order-refund" }));
      expect(
        await within(await screen.findByLabelText("Output of the ask agent for feat/order-refund")).findByText(/copies the currency/),
      ).toBeTruthy();

      const running = await rowOf(/Show the merge agent for feat\/coupon-api/);
      fireEvent.click(within(running).getByRole("button", { name: "Stop the merge agent for feat/coupon-api" }));
      await waitFor(() => expect(within(running).getByText("Failed")).toBeTruthy());
      expect(within(running).queryByRole("button", { name: /^Stop/ })).toBeNull();
    });

    it("says when no agent ran yet", async () => {
      const client = createMockClient();
      client.listAgents = async () => [];
      mount("runs", client);
      expect(await screen.findByText("No agent runs yet")).toBeTruthy();
    });
  });

  describe("Skills", () => {
    it("groups the installs by agent and installs or updates where it may", async () => {
      mount("skills");
      const table = await screen.findByRole("table", { name: "Connector skill" });
      await within(table).findByText("Claude Code");
      expect(within(table).getByText("Codex")).toBeTruthy();
      const claude = within(table).getByRole("rowgroup", { name: "Claude Code" });
      const codex = within(table).getByRole("rowgroup", { name: "Codex" });
      const web = within(claude).getByRole("rowheader", { name: /^web/ }).closest("tr")!;
      expect(within(web).getByText("Conflict")).toBeTruthy();
      expect(within(web).getByText("Not written by Redpact: move it away, then install")).toBeTruthy();
      expect(within(web).queryByRole("button")).toBeNull();

      const billing = within(claude)
        .getByRole("rowheader", { name: /^billing-api/ })
        .closest("tr")!;
      await act(async () => {
        fireEvent.click(within(billing).getByRole("button", { name: "Update the skill for billing-api" }));
      });
      await waitFor(() => expect(within(billing).getByText("Installed")).toBeTruthy());
      const codexWeb = within(codex).getByRole("rowheader", { name: /^web/ }).closest("tr")!;
      await act(async () => {
        fireEvent.click(within(codexWeb).getByRole("button", { name: "Install the skill for web" }));
      });
      await waitFor(() => expect(within(codexWeb).getByText("Installed")).toBeTruthy());
      expect(within(web).getByText("Conflict")).toBeTruthy();
    });

    it("says in plain words why an install was refused", async () => {
      const client = createMockClient();
      client.installSkill = async () => {
        throw new ApiError("no_worktree", 422);
      };
      mount("skills", client);
      const claude = await screen.findByRole("rowgroup", { name: "Claude Code" });
      const billing = within(claude)
        .getByRole("rowheader", { name: /^billing-api/ })
        .closest("tr")!;
      await act(async () => {
        fireEvent.click(within(billing).getByRole("button", { name: "Update the skill for billing-api" }));
      });
      expect(await within(billing).findByText("The repository's folder is no longer a worktree.")).toBeTruthy();
    });
  });

  describe("Permissions", () => {
    it("shows each role's fixed limits", async () => {
      mount("permissions");
      const table = await screen.findByRole("table", { name: "Limits" });
      const ask = (await within(table).findByRole("rowheader", { name: "ask" })).closest("tr")!;
      expect(within(ask).getByText("Nothing")).toBeTruthy();
      expect(within(ask).getByText("30 min")).toBeTruthy();
      expect(screen.getByText(/Unreadable to every agent/).textContent).toContain("and Redpact's data folder");
    });

    it("shows how to sign in with the local Codex CLI", async () => {
      mount("permissions");
      const section = await screen.findByRole("region", { name: "Sign-in" });
      expect(await within(section).findByText("codex login")).toBeTruthy();
    });

    it("signs agents in with Claude through the browser and stores the token", async () => {
      const client = createMockClient();
      const submit = vi.spyOn(client, "submitAgentLoginCode");
      mount("permissions", client);
      await act(async () => {
        fireEvent.click(await screen.findByRole("button", { name: "Sign in with Claude…" }));
      });
      const dialog = screen.getByRole("dialog", { name: "Sign in with Claude" });
      const link = await within(dialog).findByRole("link", { name: "Open the sign-in page" });
      expect(link.getAttribute("href")).toMatch(/^https:\/\/claude\.(ai|com)\//);
      expect(link.getAttribute("rel")).toContain("noopener");
      fireEvent.change(within(dialog).getByLabelText("Code from the sign-in page"), { target: { value: "Ab3_x9#Rk3m9" } });
      await act(async () => {
        fireEvent.click(within(dialog).getByRole("button", { name: "Finish" }));
      });
      expect(submit).toHaveBeenCalledWith("Ab3_x9#Rk3m9");
      expect(await screen.findByText("Stored · agents sign in with it")).toBeTruthy();
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    it("cancels a browser sign-in", async () => {
      const client = createMockClient();
      const cancel = vi.spyOn(client, "cancelAgentLogin");
      mount("permissions", client);
      await act(async () => {
        fireEvent.click(await screen.findByRole("button", { name: "Sign in with Claude…" }));
      });
      const dialog = screen.getByRole("dialog", { name: "Sign in with Claude" });
      await within(dialog).findByRole("link", { name: "Open the sign-in page" });
      await act(async () => {
        fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
      });
      expect(cancel).toHaveBeenCalled();
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(screen.getByText("Not stored · agents use your claude login")).toBeTruthy();
    });

    it("stores a setup token from a password field and keeps no copy", async () => {
      const client = createMockClient();
      const store = vi.spyOn(client, "storeAgentToken");
      mount("permissions", client);
      expect(await screen.findByText("Not stored · agents use your claude login")).toBeTruthy();
      fireEvent.click(screen.getByRole("button", { name: "Store token…" }));
      const dialog = screen.getByRole("dialog", { name: "Store a Claude setup token" });
      const field = within(dialog).getByLabelText("Setup token") as HTMLInputElement;
      expect(field.type).toBe("password");
      fireEvent.change(field, { target: { value: "sk-ant-oat01-secret" } });
      await act(async () => {
        fireEvent.click(within(dialog).getByRole("button", { name: "Store token" }));
      });
      expect(store).toHaveBeenCalledWith("sk-ant-oat01-secret");
      expect(await screen.findByText("Stored · agents sign in with it")).toBeTruthy();
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(document.body.innerHTML).not.toContain("sk-ant-oat01-secret");
    });

    it("refuses a malformed token and says why", async () => {
      mount("permissions");
      fireEvent.click(await screen.findByRole("button", { name: "Store token…" }));
      const dialog = screen.getByRole("dialog");
      fireEvent.change(within(dialog).getByLabelText("Setup token"), { target: { value: "two words" } });
      await act(async () => {
        fireEvent.click(within(dialog).getByRole("button", { name: "Store token" }));
      });
      expect(await within(dialog).findByText(/one line without spaces/)).toBeTruthy();
      expect((within(dialog).getByLabelText("Setup token") as HTMLInputElement).value).toBe("");
    });

    it("asks before replacing or removing a stored token", async () => {
      const client = createMockClient();
      await client.storeAgentToken("first-token");
      const store = vi.spyOn(client, "storeAgentToken");
      const clear = vi.spyOn(client, "clearAgentToken");
      mount("permissions", client);

      fireEvent.click(await screen.findByRole("button", { name: "Replace token…" }));
      let dialog = screen.getByRole("dialog", { name: "Replace the Claude setup token" });
      fireEvent.change(within(dialog).getByLabelText("Setup token"), { target: { value: "second-token" } });
      fireEvent.click(within(dialog).getByRole("button", { name: "Replace token" }));
      expect(store).not.toHaveBeenCalled();
      expect(within(dialog).getByText(/replaces the token agents use now/)).toBeTruthy();
      await act(async () => {
        fireEvent.click(within(dialog).getByRole("button", { name: "Yes, replace it" }));
      });
      expect(store).toHaveBeenCalledWith("second-token");

      fireEvent.click(await screen.findByRole("button", { name: "Remove" }));
      dialog = screen.getByRole("dialog", { name: "Remove the Claude setup token" });
      expect(clear).not.toHaveBeenCalled();
      await act(async () => {
        fireEvent.click(within(dialog).getByRole("button", { name: "Remove token" }));
      });
      expect(clear).toHaveBeenCalled();
      expect(await screen.findByText("Not stored · agents use your claude login")).toBeTruthy();
    });
  });
});
