import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { ClientProvider } from "../../api/provider";
import { createMockClient } from "../../mock/client";
import { TestsPage } from "./TestsPage";

async function mount(branch: string) {
  const client = createMockClient();
  const id = (await client.listCheckouts()).find((c) => c.branch === branch)!.id;
  render(
    <ClientProvider client={client}>
      <TestsPage checkoutId={id} />
    </ClientProvider>,
  );
}

const list = () => screen.getByRole("region", { name: "Tests in this run" });
const pick = (name: string) => within(list()).getByRole("button", { name: new RegExp(`^${name}\\b`) });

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
        <TestsPage checkoutId={checkout.id} />
      </ClientProvider>,
    );
    expect(await screen.findByText(/Duplicate entry/)).toBeTruthy();
    expect(screen.getByText(/POST .*409/)).toBeTruthy();
    expect(screen.getByText("already waiting")).toBeTruthy();
    expect(screen.getByText("Second entry rejected")).toBeTruthy();
  });

  it("lists each new failure under its test, picks the first and marks its lines in the test's log", async () => {
    await mount("fix/payment-timeout");
    await screen.findByRole("region", { name: "Tests in this run" });
    // No run heading: the tab and the rows say what the run means.
    expect(screen.queryByRole("heading", { level: 2, name: /new failure/ })).toBeNull();

    // The failed cases are a list of their own under their test, drawn
    // hanging off it.
    const cases = within(list()).getByRole("list", { name: "api failures" });
    expect(cases.classList.contains("test-cases")).toBe(true);
    expect(within(cases).getAllByRole("listitem")).toHaveLength(2);

    const first = pick("capture_is_idempotent");
    expect(first.getAttribute("aria-pressed")).toBe("true");
    expect(first.textContent).toContain("PaymentClientTest");
    expect(first.textContent).toContain("expected status 200 but was 502");
    expect(pick("checkout_with_slow_gateway").getAttribute("aria-pressed")).toBe("false");
    expect(within(list()).getByText("New failure")).toBeTruthy();

    // The log pane beside the list holds the whole log of the case's test.
    const log = await screen.findByLabelText("api log");
    expect(log.closest("[aria-label='Tests in this run']")).toBeNull();
    expect(log.textContent).toContain("BUILD FAILED");
    const marked = within(log).getByRole("group", { name: "Failing assertion" });
    expect(marked.textContent).toContain("expected status 200 but was 502");

    // Picking the other case marks its own lines.
    await act(async () => {
      fireEvent.click(pick("checkout_with_slow_gateway"));
    });
    expect(pick("checkout_with_slow_gateway").getAttribute("aria-pressed")).toBe("true");
    const next = within(await screen.findByLabelText("api log")).getByRole("group", { name: "Failing assertion" });
    expect(next).not.toBe(marked);
  });

  it("shows a running run's tests as they finish, with the running test's log picked", async () => {
    await mount("feat/search-index");
    await screen.findByRole("region", { name: "Tests in this run" });
    expect(screen.queryByRole("heading", { level: 2 })).toBeNull();
    expect(within(list()).getByText("Passed")).toBeTruthy();
    expect(within(list()).getByText("Running")).toBeTruthy();
    expect(pick("api").getAttribute("aria-pressed")).toBe("true");
    expect((await screen.findByLabelText("api log")).textContent).toContain("> Task :apiTest");

    // A finished test's log opens when it is picked.
    await act(async () => {
      fireEvent.click(pick("unit"));
    });
    expect((await screen.findByLabelText("unit log")).textContent).toContain("BUILD SUCCESSFUL");
  });

  it("says under its row, as plain text, why a test did not finish", async () => {
    await mount("feat/stock-alerts");
    await screen.findByRole("region", { name: "Tests in this run" });
    expect(within(list()).getByText("Did not finish")).toBeTruthy();
    expect(within(list()).queryByRole("heading", { level: 4 })).toBeNull();
    expect(pick("api").textContent).toContain("redpact doctor lists what is missing");
  });

  it("lists the tests of a run that passed and shows the first one's log", async () => {
    await mount("feat/order-refund");
    await screen.findByRole("region", { name: "Tests in this run" });
    expect(within(list()).getAllByText("Passed")).toHaveLength(2);
    const [first] = within(list()).getAllByRole("button");
    expect(first.getAttribute("aria-pressed")).toBe("true");
    expect(await screen.findByLabelText(/ log$/)).toBeTruthy();
  });
});
