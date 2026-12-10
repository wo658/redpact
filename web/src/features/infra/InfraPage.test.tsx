import { ToastRegion } from "../../ui/Toast";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Client } from "../../api/client";
import { ClientProvider } from "../../api/provider";
import type { Project } from "../../api/types";
import { createMockClient } from "../../mock/client";
import { mockProjects } from "../../mock/projects";
import { InfraPage } from "./InfraPage";

const [commerce, ledger] = mockProjects;

function mount(project: Project, client: Client = createMockClient()) {
  render(
    <ClientProvider client={client}>
      <ToastRegion>
        <InfraPage project={project} />
      </ToastRegion>
    </ClientProvider>,
  );
  return client;
}

describe("InfraPage", () => {
  afterEach(() => cleanup());

  it("lists the services with their state and what each is", async () => {
    mount(commerce);
    const list = await screen.findByRole("list", { name: "Services" });
    const postgres = await within(list).findByRole("listitem", { name: "postgres" });
    expect(within(postgres).getByText("Starting")).toBeTruthy();
    expect(postgres.textContent).toContain("postgres:16 · 1 running · Starting for 1 worktree");
    const app = within(list).getByRole("listitem", { name: "shop-api" });
    expect(within(app).getByText("Ready")).toBeTruthy();
    expect(app.textContent).toContain("App of shop-api · Uses postgres, redis, billing-api, llm · 1 running");
    expect(within(list).getByRole("listitem", { name: "llm" }).textContent).toContain("external · Variants mock, api");
    // Worktree copies have no backing yet.
    expect(screen.queryByText("Worktree copies")).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("says Docker is down in a toast, and checks again", async () => {
    const client = createMockClient();
    const getStack = vi.spyOn(client, "getStack");
    mount(ledger, client);
    const alert = await screen.findByRole("status", { name: "Docker is not reachable" });
    expect(within(alert).getByText("Docker is not reachable")).toBeTruthy();
    expect(within(alert).getByText(/Docker Desktop, OrbStack or colima/)).toBeTruthy();
    expect(within(await screen.findByRole("listitem", { name: "postgres" })).getByText("Down")).toBeTruthy();
    const calls = getStack.mock.calls.length;
    await act(async () => {
      fireEvent.click(within(alert).getByRole("button", { name: "Check again" }));
    });
    expect(getStack.mock.calls.length).toBe(calls + 1);
  });

  it("shows the diagram beside the services, with no tabs to switch", async () => {
    mount(commerce);
    const arch = await screen.findByRole("region", { name: "Architecture" });
    const services = screen.getByRole("region", { name: "Services" });
    expect(arch.parentElement).toBe(services.parentElement);
    expect(arch.parentElement?.classList.contains("infra-split")).toBe(true);
    expect(within(services).getByRole("heading", { name: "Services" })).toBeTruthy();
    // The frame names the half; the heading is there for screen readers.
    expect(within(arch).getByRole("heading", { name: "Architecture" }).classList.contains("sr-only")).toBe(true);
    expect(screen.queryByRole("tablist")).toBeNull();
    expect(await within(services).findByRole("listitem", { name: "postgres" })).toBeTruthy();
    expect(await within(arch).findByTitle("Commerce architecture")).toBeTruthy();
  });

  it("shows the agent's diagram in a sandboxed frame with when it came", async () => {
    mount(commerce);
    const frame = (await screen.findByTitle("Commerce architecture")) as HTMLIFrameElement;
    expect(frame.tagName).toBe("IFRAME");
    expect(frame.getAttribute("sandbox")).toBe("");
    expect(frame.getAttribute("src")).toMatch(/commerce.*\.html/);
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it("says how an agent hands a diagram in when there is none", async () => {
    const client = createMockClient();
    vi.spyOn(client, "getDiagram").mockResolvedValue(null);
    mount(ledger, client);
    expect(await screen.findByText("No architecture diagram yet")).toBeTruthy();
    expect(screen.getByText("redpact project diagram <file.html>")).toBeTruthy();
    expect(screen.getByText("Ask your coding agent to draw one.").previousElementSibling?.tagName).toBe("BR");
    expect(screen.queryByTitle(/architecture$/)).toBeNull();
    // The empty diagram keeps its frame, so the half still reads as a screen.
    expect(screen.getByText("No architecture diagram yet").closest(".arch-frame")).toBeTruthy();
  });

  it("says in one quiet line that there are no services, where the list would be", async () => {
    const client = createMockClient();
    vi.spyOn(client, "getStack").mockResolvedValue({ projectId: ledger.id, services: [] });
    mount(ledger, client);
    const services = await screen.findByRole("region", { name: "Services" });
    const line = await within(services).findByText(/^No services yet\./);
    expect(line.textContent).toBe("No services yet. An agent sets them up with redpact project.");
    expect(services.querySelector(".state")).toBeNull();
  });
});
