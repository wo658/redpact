import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { ClientProvider } from "../../api/provider";
import { createMockClient } from "../../mock/client";
import { TestsPage } from "./TestsPage";

// The project the mock's shop-api work belongs to.
const PROJECT = "a1c4e9f02b7d";

async function mount(branch: string) {
  const client = createMockClient();
  const id = (await client.listCheckouts()).find((c) => c.branch === branch)!.id;
  render(
    <ClientProvider client={client}>
      <TestsPage checkoutId={id} projectId={PROJECT} />
    </ClientProvider>,
  );
}

describe("TestsPage", () => {
  afterEach(cleanup);

  it("shows exploratory evidence before the first automated run", async () => {
    const client = createMockClient();
    const checkout = (await client.listCheckouts())[0]!;
    client.getCheckout = async () => ({
      ...checkout,
      lastRunId: null,
      explorations: [
        {
          title: "Duplicate entry",
          commit: "123456789",
          started: "2026-12-05T01:00:00Z",
          result: "pass",
          note: "Second entry rejected",
          requests: [{ method: "POST", path: "/wait", status: "409", durationMs: 12, request: "user=one", response: "already waiting" }],
        },
      ],
    });
    render(
      <ClientProvider client={client}>
        <TestsPage checkoutId={checkout.id} projectId={PROJECT} />
      </ClientProvider>,
    );
    expect(await screen.findByText(/Duplicate entry/)).toBeTruthy();
    expect(screen.getByText(/POST .*409/)).toBeTruthy();
    expect(screen.getByText("already waiting")).toBeTruthy();
    expect(screen.getByText("Second entry rejected")).toBeTruthy();
  });

  it("shows one card per new failure, its log excerpt with the failing assertion marked", async () => {
    await mount("fix/payment-timeout");
    expect(await screen.findByRole("heading", { level: 2, name: "2 new failures vs main" })).toBeTruthy();
    // The run's facts, and the uncommitted work it could not have tested.
    expect(screen.getByText(/1 uncommitted file, not in this run/).textContent).toMatch(/^\w{7} · 15 passed · 1 uncommitted file/);

    const card = screen.getByRole("region", { name: "capture_is_idempotent" });
    expect(
      within(card)
        .getByRole("button", { name: /capture_is_idempotent details/ })
        .getAttribute("aria-expanded"),
    ).toBe("true");
    expect(within(card).getByText("PaymentClientTest")).toBeTruthy();
    const log = await within(card).findByLabelText("capture_is_idempotent log excerpt");
    expect(log.textContent).toContain("[redpact] failed case 1 of 2: PaymentClientTest > capture_is_idempotent");
    expect(within(log).getByRole("group", { name: "Failing assertion" }).textContent).toContain("expected status 200 but was 502");
    expect(within(card).getByRole("button", { name: "Copy capture_is_idempotent log excerpt" })).toBeTruthy();
    expect(screen.getByRole("region", { name: "checkout_with_slow_gateway" })).toBeTruthy();

    // Full log opens the whole log in the card, and closes it again.
    await act(async () => {
      fireEvent.click(within(card).getByRole("button", { name: "Full log" }));
    });
    expect((await within(card).findByLabelText("api full log")).textContent).toContain("BUILD FAILED");
    expect(within(card).getByRole("button", { name: "Full log" }).getAttribute("aria-expanded")).toBe("true");
  });

  it("shows a running run's progress per test, with the running test's log so far", async () => {
    await mount("feat/search-index");
    expect(await screen.findByRole("heading", { level: 2, name: /^Run on \w{7}$/ })).toBeTruthy();
    expect(screen.getAllByText("Running")[0]).toBeTruthy();
    const list = screen.getByRole("region", { name: "Tests in this run" });
    expect(
      within(list)
        .getAllByRole("heading", { level: 3 })
        .map((h) => h.textContent),
    ).toEqual(["unit", "api"]);
    expect(within(list).getByText("Passed")).toBeTruthy();
    expect(within(list).getByText("Running")).toBeTruthy();
    expect((await within(list).findByLabelText("api log so far")).textContent).toContain("> Task :apiTest");
    // The finished test's log opens on request.
    expect(within(list).queryByLabelText("unit log")).toBeNull();
    await act(async () => {
      fireEvent.click(within(list).getByRole("button", { name: "Open the unit test log" }));
    });
    expect((await within(list).findByLabelText("unit log")).textContent).toContain("BUILD SUCCESSFUL");
  });

  it("says why a test did not finish", async () => {
    await mount("feat/stock-alerts");
    expect(await screen.findByRole("heading", { level: 2, name: "api could not run" })).toBeTruthy();
    expect(screen.getByText(/not_run/)).toBeTruthy();
    const list = screen.getByRole("region", { name: "Tests in this run" });
    expect(within(list).getByText("Did not finish")).toBeTruthy();
    expect(within(list).getByRole("heading", { level: 4, name: "The command did not finish" })).toBeTruthy();
    expect(within(list).getByText(/exit 126/).textContent).toContain("redpact doctor lists what is missing");
  });

  it("lists the tests of a run that passed", async () => {
    await mount("feat/order-refund");
    expect(await screen.findByRole("heading", { level: 2, name: "All 2 tests passed" })).toBeTruthy();
    expect(within(screen.getByRole("region", { name: "Tests in this run" })).getAllByText("Passed")).toHaveLength(2);
  });
});
