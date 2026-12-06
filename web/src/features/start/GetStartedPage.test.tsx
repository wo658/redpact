import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Client } from "../../api/client";
import { ClientProvider } from "../../api/provider";
import { createMockClient } from "../../mock/client";
import { GetStartedPage } from "./GetStartedPage";

const NoDialog = () => null;

function mount(client: Client = createMockClient()) {
  render(
    <ClientProvider client={client}>
      <GetStartedPage signIn={NoDialog} />
    </ClientProvider>,
  );
  return client;
}

const steps = () => screen.getByRole("navigation", { name: "Get started steps" });

describe("GetStartedPage", () => {
  afterEach(() => cleanup());

  it("opens on the first step not done: the machine is ready, agents cannot sign in yet", async () => {
    mount();
    expect(await screen.findByRole("heading", { name: "Sign-in for agents" })).toBeTruthy();
    expect(screen.getByText(/Redpact runs your tests/).textContent).toContain("\n");
    expect(await screen.findByText(/No token is stored and the claude CLI is not logged in/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Sign in with Claude…" })).toBeTruthy();
    expect(within(steps()).getByRole("button", { name: /This machine.*Done/ })).toBeTruthy();
  });

  it("shows the machine's tools", async () => {
    mount();
    fireEvent.click(await within(steps()).findByRole("button", { name: /This machine/ }));
    expect(await screen.findByText("git 2.47.0")).toBeTruthy();
    expect(screen.getByText("unix:///var/run/docker.sock")).toBeTruthy();
  });

  it("adds a repository by path and says when a folder is not one", async () => {
    const client = createMockClient();
    const add = vi.spyOn(client, "addCheckout");
    mount(client);
    fireEvent.click(await within(steps()).findByRole("button", { name: /Repositories/ }));
    const field = screen.getByLabelText("Path to a repository or one of its worktrees");

    fireEvent.change(field, { target: { value: "/tmp/nothing" } });
    fireEvent.click(screen.getByRole("button", { name: "Add" }));
    expect(await screen.findByText(/No git repository at \/tmp\/nothing/)).toBeTruthy();

    fireEvent.change(field, { target: { value: "~/src/web" } });
    fireEvent.click(screen.getByRole("button", { name: "Add" }));
    expect(await screen.findByText(/Added web/)).toBeTruthy();
    expect(add).toHaveBeenLastCalledWith("~/src/web");
  });

  it("removes an added repository that no run named", async () => {
    const client = createMockClient();
    const remove = vi.spyOn(client, "removeCheckout");
    mount(client);
    fireEvent.click(await within(steps()).findByRole("button", { name: /Repositories/ }));
    const list = await screen.findByRole("list", { name: "Added repositories" });
    await within(list).findByText("shop-api");
    expect(within(list).queryByRole("button", { name: "Remove shop-api" })).toBeNull();
    fireEvent.click(await within(list).findByRole("button", { name: "Remove web" }));
    await waitFor(() => expect(remove).toHaveBeenCalledWith("7e0c5a91d2b4"));
  });

  it("sends each repository without settings to Set up", async () => {
    mount();
    fireEvent.click(await within(steps()).findByRole("button", { name: /Tests/ }));
    const link = await screen.findByRole("link", { name: "Set up web" });
    expect(link.getAttribute("href")).toMatch(/^#\/setup\//);
  });
});
