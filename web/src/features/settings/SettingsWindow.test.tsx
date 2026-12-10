import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Client } from "../../api/client";
import { ClientProvider } from "../../api/provider";
import { createMockClient } from "../../mock/client";
import { mockProjects, mockRepos } from "../../mock/projects";
import { SettingsWindow, type SettingsPane } from "./SettingsWindow";

const commerce = mockProjects[0];
const repos = mockRepos.filter((r) => commerce.repoIds.includes(r.id));

// The shell passes the Agents sign-in group; a stand-in marks its place.
// Its own dialog opens over Settings, as the token dialogs do.
function SignIn() {
  return (
    <section aria-label="Sign-in">
      <div role="dialog" aria-modal="true" aria-label="Store a Claude setup token">
        <input aria-label="Setup token" />
      </div>
    </section>
  );
}

function mount(pane?: SettingsPane, client: Client = createMockClient(), onClose = vi.fn()) {
  render(
    <ClientProvider client={client}>
      <SettingsWindow project={commerce} repos={repos} signIn={SignIn} onClose={onClose} />
    </ClientProvider>,
  );
  if (pane) {
    fireEvent.click(within(screen.getByRole("navigation", { name: "Settings" })).getByRole("button", { name: pane }));
  }
  return onClose;
}

// openRepo opens a repository's settings from the Repositories list.
async function openRepo(name: string) {
  await act(async () => {
    fireEvent.click(await screen.findByRole("button", { name: `Open ${name} settings` }));
  });
}

describe("SettingsWindow", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    delete document.documentElement.dataset.theme;
  });

  // A window over the current screen, as macOS Settings: a sidebar picks
  // the part, grouped by where it lives.
  it("opens as a window whose sidebar picks the part", async () => {
    mount();
    const win = screen.getByRole("dialog", { name: "Settings" });
    expect(win.getAttribute("aria-modal")).toBe("true");
    const nav = within(win).getByRole("navigation", { name: "Settings" });
    expect(nav.textContent).toContain(`Project · ${commerce.name}`);
    expect(nav.textContent).toContain("On this computer");
    const parts = within(nav).getAllByRole("button");
    expect(parts.map((b) => b.textContent)).toEqual(["Repositories", "This browser", "Agents", "This machine"]);
    expect(within(nav).getByRole("button", { current: "page" }).textContent).toBe("Repositories");
    expect(within(win).getByRole("heading", { level: 2, name: "Repositories" })).toBeTruthy();
    fireEvent.click(within(nav).getByRole("button", { name: "This machine" }));
    expect(within(win).getByRole("heading", { level: 2, name: "This machine" })).toBeTruthy();
    expect(await screen.findByText("unix:///var/run/docker.sock")).toBeTruthy();
  });

  it("closes from its button and on Esc, but not on an Esc meant for a dialog over it", async () => {
    const onClose = mount("Agents");
    fireEvent.keyDown(screen.getByLabelText("Setup token"), { key: "Escape" });
    expect(onClose).not.toHaveBeenCalled();
    fireEvent.keyDown(screen.getByRole("heading", { level: 2, name: "Agents" }), { key: "Escape" });
    expect(onClose).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole("button", { name: "Close settings" }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it("names the project's services and links to Infra", async () => {
    mount();
    const link = await screen.findByRole("link", { name: /Services/ });
    expect(link.getAttribute("href")).toBe("#/infra/services");
    expect(await within(link).findByText("web, shop-api, billing-api, llm, postgres, redis")).toBeTruthy();
  });

  // Each repository row says what its settings file holds; a missing file
  // is said in the same grey words.
  it("lists the repositories, each with what its settings hold", async () => {
    mount();
    const list = await screen.findByRole("region", { name: "Repositories" });
    const shop = await within(list).findByRole("button", { name: "Open shop-api settings" });
    expect(await within(shop).findByText("3 tests · 2 run by default")).toBeTruthy();
    expect(within(within(list).getByRole("button", { name: "Open web settings" })).getByText("No settings file")).toBeTruthy();
  });

  it("opens a repository's settings, with a back button to the list", async () => {
    mount();
    await openRepo("billing-api");
    expect(screen.getByRole("heading", { level: 2, name: "billing-api" })).toBeTruthy();
    expect(await screen.findByRole("listitem", { name: "unit" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Back to repositories" }));
    expect(screen.getByRole("heading", { level: 2, name: "Repositories" })).toBeTruthy();
    // Another part and back again starts at the list.
    await openRepo("shop-api");
    fireEvent.click(screen.getByRole("button", { name: "This browser" }));
    fireEvent.click(screen.getByRole("button", { name: "Repositories" }));
    expect(screen.getByRole("heading", { level: 2, name: "Repositories" })).toBeTruthy();
  });

  it("shows everything a repository's settings declare", async () => {
    mount();
    await openRepo("shop-api");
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

  it("shows this machine's settings, the agents' sign-in and this browser's layout", async () => {
    mount("This machine");
    const runtime = await screen.findByRole("region", { name: "Runtime" });
    expect(await within(runtime).findByText("unix:///var/run/docker.sock")).toBeTruthy();
    expect(within(runtime).getByText("127.0.0.1:23357")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Agents" }));
    expect(screen.getByRole("region", { name: "Sign-in" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "This browser" }));
    expect(screen.getByRole("button", { name: "Reset pane sizes" })).toBeTruthy();
  });

  // The limits every role runs under, moved here from Agents › Permissions.
  it("shows each agent role's fixed limits under Agents", async () => {
    mount("Agents");
    const limits = await screen.findByRole("region", { name: "Limits" });
    const table = await within(limits).findByRole("table", { name: "Limits" });
    const ask = (await within(table).findByRole("rowheader", { name: "ask" })).closest("tr")!;
    expect(within(ask).getByText("Nothing")).toBeTruthy();
    expect(within(ask).getByText("30 min")).toBeTruthy();
    expect(within(limits).getByText(/Unreadable to every agent/).textContent).toContain("and Redpact's data folder");
    expect(within(limits).queryByRole("link")).toBeNull();
  });

  // The skill installed for you covers every repository, so a repository's
  // own copy only matters where it is missing for you.
  it("says where each agent has the skill and gives the command where it does not", async () => {
    const client = createMockClient();
    const list = client.listSkills.bind(client);
    client.listSkills = async (project) => {
      const o = await list(project);
      const codex = o.agents.find((a) => a.target === "codex")!;
      codex.places = codex.places.map((p) => (p.repoName === "shop-api" ? { ...p, state: "installed" } : p));
      return o;
    };
    mount("Agents", client);
    const skills = await screen.findByRole("region", { name: "Skills" });
    expect(within(skills).queryByRole("link")).toBeNull();

    const claude = await within(skills).findByRole("listitem", { name: "Claude Code" });
    expect(await within(claude).findByText("Installed for you")).toBeTruthy();
    expect(within(claude).queryByRole("button")).toBeNull();
    expect(within(claude).queryByText(/plugin install/)).toBeNull();

    const codex = within(skills).getByRole("listitem", { name: "Codex" });
    expect(within(codex).getByText("Not installed for you")).toBeTruthy();
    expect(within(codex).getByText("codex plugin marketplace add wo658/redpact && codex plugin add redpact@redpact")).toBeTruthy();
    expect(within(codex).getByText("Installed in shop-api")).toBeTruthy();
    expect(within(codex).getByRole("button", { name: "Copy the Codex install command" })).toBeTruthy();
  });

  // A setting with a few fixed choices is a dropdown.
  it("picks the theme from a dropdown", async () => {
    mount("This browser");
    expect(screen.queryByRole("radiogroup")).toBeNull();
    const theme = screen.getByRole("button", { name: "Theme: System" });
    expect(theme.getAttribute("aria-haspopup")).toBe("menu");
    fireEvent.keyDown(theme, { key: "Enter" });
    const items = await screen.findAllByRole("menuitemradio");
    expect(items.map((i) => i.textContent)).toEqual(["System", "Light", "Dark"]);
    await act(async () => {
      fireEvent.click(screen.getByRole("menuitemradio", { name: "Dark" }));
    });
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(screen.getByRole("button", { name: "Theme: Dark" })).toBeTruthy();
  });

  it("shows the runtime's version", async () => {
    mount("This machine");
    const runtime = await screen.findByRole("region", { name: "Runtime" });
    expect(await within(runtime).findByText("v0.1.0")).toBeTruthy();
  });

  it("installs a newer build from the Version row and reloads once the runtime runs it", async () => {
    const mock = createMockClient();
    let running = "v0.1.0";
    let applied = 0;
    const reload = vi.fn();
    vi.stubGlobal("location", { ...window.location, reload });
    mount("This machine", {
      ...mock,
      getHealth: async () => ({ version: running }),
      getUpdate: async () => ({
        current: "v0.1.0",
        latest: "v0.2.0",
        available: true,
        checkedAt: "2026-12-07T00:05:00Z",
        fromSource: false,
        updating: applied > 0,
      }),
      applyUpdate: async () => {
        applied++;
        return { current: "v0.1.0", latest: "v0.2.0", available: true, fromSource: false, updating: true };
      },
    });
    const version = await screen.findByRole("listitem", { name: "Version" });
    expect(within(version).getByText(/Checks once a day for a new release/)).toBeTruthy();
    const notes = within(version).getByRole("link", { name: "What's new in v0.2.0" });
    expect(notes.getAttribute("href")).toBe("https://github.com/wo658/redpact/releases/tag/v0.2.0");
    await act(async () => {
      fireEvent.click(await within(version).findByRole("button", { name: "Update to v0.2.0" }));
    });
    expect(applied).toBe(1);
    expect(await within(version).findByText(/Restarting on v0.2.0/)).toBeTruthy();
    // The runtime comes back on the new build; the page reloads to run it.
    running = "v0.2.0";
    await waitFor(() => expect(reload).toHaveBeenCalled(), { timeout: 3000 });
  });

  it("checks for a new release on demand, before the next daily check", async () => {
    const mock = createMockClient();
    let latest = "v0.1.0";
    let checks = 0;
    const view = () => ({
      current: "v0.1.0",
      latest,
      available: latest !== "v0.1.0",
      checkedAt: "2026-12-09T00:08:00Z",
      fromSource: false,
      updating: false,
    });
    mount("This machine", {
      ...mock,
      getHealth: async () => ({ version: "v0.1.0" }),
      getUpdate: async () => view(),
      checkUpdate: async () => {
        checks++;
        // A release went out after this morning's check.
        latest = "v0.1.1";
        return view();
      },
    });
    const version = await screen.findByRole("listitem", { name: "Version" });
    expect(within(version).queryByRole("button", { name: /Update to/ })).toBeNull();
    await act(async () => {
      fireEvent.click(await within(version).findByRole("button", { name: "Check now" }));
    });
    expect(checks).toBe(1);
    expect(await within(version).findByRole("button", { name: "Update to v0.1.1" })).toBeTruthy();
  });

  it("shows why a check on demand failed", async () => {
    const mock = createMockClient();
    mount("This machine", {
      ...mock,
      checkUpdate: async () => {
        throw new Error("download: 503");
      },
    });
    const version = await screen.findByRole("listitem", { name: "Version" });
    await act(async () => {
      fireEvent.click(await within(version).findByRole("button", { name: "Check now" }));
    });
    expect(await within(version).findByText(/download: 503/)).toBeTruthy();
  });

  it("does not offer updates to a build from source", async () => {
    const mock = createMockClient();
    mount("This machine", {
      ...mock,
      getUpdate: async () => ({ current: "dev+abc", available: false, fromSource: true, updating: false }),
    });
    const version = await screen.findByRole("listitem", { name: "Version" });
    expect(await within(version).findByText(/Built from source/)).toBeTruthy();
    expect(within(version).queryByRole("button")).toBeNull();
  });
});
