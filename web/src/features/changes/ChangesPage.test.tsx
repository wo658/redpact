import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { ClientProvider } from "../../api/provider";
import { createMockClient } from "../../mock/client";
import { ChangesPage } from "./ChangesPage";

async function mount(branch: string, file?: string) {
  const client = createMockClient();
  const id = (await client.listCheckouts()).find((c) => c.branch === branch)!.id;
  render(
    <ClientProvider client={client}>
      <ChangesPage checkoutId={id} file={file} />
    </ClientProvider>,
  );
}

describe("ChangesPage", () => {
  afterEach(cleanup);

  it("lists the changed files with their marks and totals beside the open file's diff", async () => {
    await mount("feat/order-refund");
    const files = await screen.findByRole("region", { name: "Files" });
    // The totals are on the Diff tab; the list starts with the files.
    expect(within(files).queryByText(/^\+312/)).toBeNull();
    const tree = within(files).getByRole("tree", { name: "Changed files" });
    const row = within(tree).getByTitle("src/orders/OrderController.kt");
    // The counts, then the change letter, as the design orders them.
    expect(row.textContent).toBe("OrderController.kt+36 −4M");
    expect(within(row).getByTitle("Modified")).toBeTruthy();

    // The first file is open; picking another opens it.
    const viewer = screen.getByRole("region", { name: "V14__refund.sql" });
    expect(within(viewer).getByRole("heading", { level: 2 }).getAttribute("title")).toBe("db/migration/V14__refund.sql");
    await act(async () => {
      fireEvent.click(within(tree).getByTitle("src/orders/RefundService.kt"));
    });
    const refund = screen.getByRole("region", { name: "RefundService.kt" });
    expect(within(refund).queryByRole("radiogroup", { name: "View" })).toBeNull();
    expect(refund.textContent).toContain("class RefundService(");
  });

  it("opens on the file a report links to", async () => {
    await mount("feat/order-refund", "src/orders/RefundService.kt");
    const refund = await screen.findByRole("region", { name: "RefundService.kt" });
    expect(refund.textContent).toContain("class RefundService(");
  });

  it("wraps long lines by default, and Wrap lines turns that off", async () => {
    await mount("feat/order-refund");
    const viewer = await screen.findByRole("region", { name: "V14__refund.sql" });
    const wrap = within(viewer).getByRole("button", { name: "Wrap lines" });
    expect(wrap.getAttribute("aria-pressed")).toBe("true");
    expect(viewer.querySelector(".diff-wrap")).toBeTruthy();
    await act(async () => {
      fireEvent.click(wrap);
    });
    expect(wrap.getAttribute("aria-pressed")).toBe("false");
    expect(viewer.querySelector(".diff-wrap")).toBeNull();
  });

  it("hides the file list to give the diff the width, and shows it again", async () => {
    await mount("feat/order-refund");
    await screen.findByRole("region", { name: "Files" });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Hide files" }));
    });
    expect(screen.queryByRole("region", { name: "Files" })).toBeNull();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Show files" }));
    });
    expect(screen.getByRole("region", { name: "Files" })).toBeTruthy();
  });

  it("says when the branch changed no files", async () => {
    const client = createMockClient();
    const id = (await client.listCheckouts())[0].id;
    client.getChanges = async () => [];
    render(
      <ClientProvider client={client}>
        <ChangesPage checkoutId={id} />
      </ClientProvider>,
    );
    expect(await screen.findByRole("heading", { name: "No file changes" })).toBeTruthy();
  });
});
