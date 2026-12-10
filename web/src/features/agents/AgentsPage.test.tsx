import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { Client } from "../../api/client";
import { ClientProvider } from "../../api/provider";
import { createMockClient } from "../../mock/client";
import { mockProjects } from "../../mock/projects";
import { AgentsPage } from "./AgentsPage";

const commerce = mockProjects[0];

function mount(client: Client = createMockClient()) {
  render(
    <ClientProvider client={client}>
      <AgentsPage project={commerce} />
    </ClientProvider>,
  );
  return client;
}

const rowOf = async (name: RegExp) => (await screen.findByRole("button", { name })).closest("tr")!;

describe("AgentsPage", () => {
  afterEach(() => cleanup());

  describe("Runs", () => {
    it("lists the agents Redpact started, newest first, with their state", async () => {
      mount();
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
      mount();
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
      mount(client);
      expect(await screen.findByText("No agent runs yet")).toBeTruthy();
    });
  });

  // Skills and Permissions moved to Settings; the page holds Runs alone.
  it("shows the agents' runs with no tabs", async () => {
    mount();
    expect(await screen.findByRole("table", { name: "Agents Redpact started" })).toBeTruthy();
    expect(screen.queryByRole("tablist")).toBeNull();
  });
});
