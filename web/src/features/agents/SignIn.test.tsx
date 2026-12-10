import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Client } from "../../api/client";
import { ClientProvider } from "../../api/provider";
import { createMockClient } from "../../mock/client";
import { SignIn } from "./SignIn";

function mount(client: Client = createMockClient()) {
  render(
    <ClientProvider client={client}>
      <SignIn />
    </ClientProvider>,
  );
  return client;
}

describe("SignIn", () => {
  afterEach(() => cleanup());

  it("shows how to sign in with the local Codex CLI", async () => {
    mount();
    const section = await screen.findByRole("region", { name: "Sign-in" });
    expect(await within(section).findByText("codex login")).toBeTruthy();
  });

  it("signs agents in with Claude through the browser and stores the token", async () => {
    const client = createMockClient();
    const submit = vi.spyOn(client, "submitAgentLoginCode");
    mount(client);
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
    mount(client);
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
    mount(client);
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
    mount();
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
    mount(client);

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
