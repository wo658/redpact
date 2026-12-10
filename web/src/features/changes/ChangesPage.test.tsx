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

  // As Xcode's code review: lines always wrap and the file list stays, so
  // neither has a toggle.
  it("always wraps lines and keeps the file list, with no toggles", async () => {
    await mount("feat/order-refund");
    const viewer = await screen.findByRole("region", { name: "V14__refund.sql" });
    expect(viewer.querySelector(".diff-wrap")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Wrap lines" })).toBeNull();
    expect(screen.queryByRole("button", { name: /files$/ })).toBeNull();
  });

  // The bar names the file by its path, as Xcode's jump bar, and counts its
  // changes with buttons to step through them. Unchanged lines left out of
  // the diff fold into one row instead of git's @@ header.
  it("counts the open file's changes and folds the lines it leaves out", async () => {
    await mount("feat/order-refund", "src/orders/OrderController.kt");
    const viewer = await screen.findByRole("region", { name: "OrderController.kt" });
    const path = within(viewer).getByRole("navigation", { name: "Path" });
    expect(Array.from(path.querySelectorAll("span")).map((s) => s.textContent)).toEqual(["src", "orders", "OrderController.kt"]);
    expect(within(viewer).getByText(/^\d+ changes?$/)).toBeTruthy();
    expect(within(viewer).getByRole("button", { name: "Previous change" })).toBeTruthy();
    expect(within(viewer).getByRole("button", { name: "Next change" })).toBeTruthy();
    expect(viewer.textContent).not.toMatch(/@@/);
    expect(viewer.textContent).toMatch(/⋯ \d+ unchanged lines?/);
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
