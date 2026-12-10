import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { readFileSync } from "node:fs";
import { join } from "node:path";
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

// The selectors kit.css makes a size container: the runs layout puts the
// list beside the output only inside one of them.
const containers = [
  ...readFileSync(join(__dirname, "../../kit.css"), "utf8").matchAll(/([^{}]+)\{[^{}]*container-type:\s*inline-size/g),
].map((m) => m[1].trim());

const rowOf = async (name: RegExp) => (await screen.findByRole("button", { name })).closest("li")!;

describe("AgentsPage", () => {
  afterEach(() => cleanup());

  describe("Runs", () => {
    it("sits in a size container, so the list goes beside the output when there is room", async () => {
      mount();
      await screen.findByRole("list", { name: "Agents Redpact started" });
      const layout = document.querySelector(".runs-layout")!;
      expect(containers.some((sel) => layout.parentElement!.closest(sel))).toBe(true);
    });

    it("lists the agents Redpact started, newest first, with their state", async () => {
      mount();
      const list = await screen.findByRole("list", { name: "Agents Redpact started" });
      await within(list).findByText("coupon-api");
      const rows = within(list).getAllByRole("listitem");
      expect(rows.map((r) => r.querySelector(".ag-work")?.textContent)).toEqual([
        "feat/coupon-api",
        "fix/payment-timeoutv1",
        "feat/order-refundv1",
        "feat/stock-alertsv1",
        "refactor/user-repositoryv1",
        "chore/upgrade-spring",
        "chore/upgrade-spring",
      ]);
      // The CLI sits under the role, as the design draws it.
      expect(within(rows[0]).getByText("claude")).toBeTruthy();
      expect(within(rows[0]).getByText("Running")).toBeTruthy();
      expect(within(rows[1]).getByText("Exited")).toBeTruthy();
      expect(within(rows[4]).getByText("Exit code 1")).toBeTruthy();
      expect(within(rows[5]).getByText("Failed")).toBeTruthy();
      expect(within(rows[6]).getByText("Not signed in")).toBeTruthy();
      expect(within(rows[6]).getByText("Sign in with claude, or store a setup token")).toBeTruthy();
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
    expect(await screen.findByRole("list", { name: "Agents Redpact started" })).toBeTruthy();
    expect(screen.queryByRole("tablist")).toBeNull();
  });
});
