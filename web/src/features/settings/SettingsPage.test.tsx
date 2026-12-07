import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Client } from "../../api/client";
import { ClientProvider } from "../../api/provider";
import { createMockClient } from "../../mock/client";
import { mockProjects, mockRepos } from "../../mock/projects";
import type { SettingsTab } from "../../model/route";
import { SettingsPage } from "./SettingsPage";

const commerce = mockProjects[0];
const repos = mockRepos.filter((r) => commerce.repoIds.includes(r.id));

// The shell passes the Agents sign-in group; a stand-in marks its place.
function SignIn() {
  return <section aria-label="Sign-in" />;
}

function mount(tab: SettingsTab = "repository", client: Client = createMockClient()) {
  render(
    <ClientProvider client={client}>
      <SettingsPage project={commerce} repos={repos} tab={tab} signIn={SignIn} />
    </ClientProvider>,
  );
}

describe("SettingsPage", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    delete document.documentElement.dataset.theme;
  });

  it("names the project's services and links to Infra", async () => {
    mount();
    const link = await screen.findByRole("link", { name: /Services/ });
    expect(link.getAttribute("href")).toBe("#/infra/services");
    expect(await within(link).findByText("app, llm, postgres, redis")).toBeTruthy();
  });

  it("splits into Repository and App tabs, each its own link", async () => {
    mount();
    const tabs = await screen.findByRole("tablist", { name: "Settings" });
    expect(within(tabs).getByRole("tab", { selected: true }).textContent).toBe("Repository");
    expect(within(tabs).getByRole("tab", { name: "App" }).getAttribute("href")).toBe("#/settings/app");
  });

  it("shows everything a repository's settings declare", async () => {
    mount();
    const tests = await screen.findByRole("region", { name: "Tests" });
    const api = await within(tests).findByRole("listitem", { name: "api" });
    expect(within(api).getByText("llm=mock")).toBeTruthy();
    expect(within(api).getByText("build/test-results/apiTest/*.xml")).toBeTruthy();
    const app = screen.getByRole("region", { name: "App under test" });
    expect(within(app).getByText("java -jar build/libs/shop-api.jar")).toBeTruthy();
    expect(within(screen.getByRole("region", { name: "Workspace" })).getByText("eclipse-temurin:21-jdk")).toBeTruthy();
    // The repository sets the language; the format comes from this machine.
    const reports = screen.getByRole("region", { name: "Work reports" });
    expect(within(within(reports).getByRole("listitem", { name: "Language" })).getByText("Repository")).toBeTruthy();
    expect(within(within(reports).getByRole("listitem", { name: "Format" })).getByText("This machine")).toBeTruthy();
    const local = await screen.findByRole("region", { name: "Local values" });
    expect(await within(local).findByText("DATABASE_URL")).toBeTruthy();
  });

  it("shows this machine's settings on the App tab", async () => {
    mount("app");
    const machine = await screen.findByRole("region", { name: "This machine" });
    expect(await within(machine).findByText("unix:///var/run/docker.sock")).toBeTruthy();
    expect(within(machine).getByText("127.0.0.1:23357")).toBeTruthy();
    expect(screen.getByRole("region", { name: "Sign-in" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Reset pane sizes" })).toBeTruthy();
  });

  it("picks the theme", async () => {
    mount("app");
    const themes = await screen.findByRole("radiogroup", { name: "Theme" });
    expect(within(themes).getByRole("radio", { checked: true }).textContent).toBe("System");
    await act(async () => {
      fireEvent.click(within(themes).getByRole("radio", { name: "Dark" }));
    });
    expect(document.documentElement.dataset.theme).toBe("dark");
  });

  it("shows the runtime's version", async () => {
    mount("app");
    const runtime = await screen.findByRole("region", { name: "Runtime" });
    expect(await within(runtime).findByText("main-d61dc2c")).toBeTruthy();
  });

  it("installs a newer build from the Version row and reloads once the runtime runs it", async () => {
    const mock = createMockClient();
    let running = "main-aaa1111";
    let applied = 0;
    const reload = vi.fn();
    vi.stubGlobal("location", { ...window.location, reload });
    mount("app", {
      ...mock,
      getHealth: async () => ({ version: running }),
      getUpdate: async () => ({
        current: "main-aaa1111",
        latest: "main-bbb2222",
        available: true,
        checkedAt: "2026-12-07T00:05:00Z",
        fromSource: false,
        updating: applied > 0,
      }),
      applyUpdate: async () => {
        applied++;
        return { current: "main-aaa1111", latest: "main-bbb2222", available: true, fromSource: false, updating: true };
      },
    });
    const version = await screen.findByRole("listitem", { name: "Version" });
    expect(within(version).getByText(/Checks once a day/)).toBeTruthy();
    await act(async () => {
      fireEvent.click(await within(version).findByRole("button", { name: "Update to main-bbb2222" }));
    });
    expect(applied).toBe(1);
    expect(await within(version).findByText(/Restarting on main-bbb2222/)).toBeTruthy();
    // The runtime comes back on the new build; the page reloads to run it.
    running = "main-bbb2222";
    await waitFor(() => expect(reload).toHaveBeenCalled(), { timeout: 3000 });
  });

  it("does not offer updates to a build from source", async () => {
    const mock = createMockClient();
    mount("app", {
      ...mock,
      getUpdate: async () => ({ current: "dev+abc", available: false, fromSource: true, updating: false }),
    });
    const version = await screen.findByRole("listitem", { name: "Version" });
    expect(await within(version).findByText(/Built from source/)).toBeTruthy();
    expect(within(version).queryByRole("button")).toBeNull();
  });
});
