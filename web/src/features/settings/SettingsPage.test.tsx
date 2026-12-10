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

  // Segments are only the page's first level; a choice inside a view is a
  // pop-up button, the value with up-down chevrons, as macOS draws one.
  it("picks the repository from a pop-up button, not a second row of segments", async () => {
    mount();
    const scope = await screen.findByRole("region", { name: "Repository" });
    expect(within(scope).queryByRole("radiogroup")).toBeNull();
    const popup = within(scope).getByRole("button", { name: repos[0].name });
    expect(popup.getAttribute("aria-haspopup")).toBe("menu");
    fireEvent.keyDown(popup, { key: "Enter" });
    const items = await screen.findAllByRole("menuitemradio");
    expect(items.map((i) => i.textContent)).toEqual(repos.map((r) => r.name));
    await act(async () => {
      fireEvent.click(screen.getByRole("menuitemradio", { name: repos[1].name }));
    });
    expect(within(scope).getByRole("button", { name: repos[1].name })).toBeTruthy();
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

  // The limits every role runs under, moved here from Agents › Permissions.
  it("shows each agent role's fixed limits on the App tab", async () => {
    mount("app");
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
    mount("app", client);
    const skills = await screen.findByRole("region", { name: "Skills" });
    expect(within(skills).queryByRole("link")).toBeNull();

    const claude = await within(skills).findByRole("listitem", { name: "Claude Code" });
    expect(await within(claude).findByText("Installed for you")).toBeTruthy();
    expect(within(claude).queryByRole("button")).toBeNull();
    expect(within(claude).queryByText(/npx skills add/)).toBeNull();

    const codex = within(skills).getByRole("listitem", { name: "Codex" });
    expect(within(codex).getByText("Not installed for you")).toBeTruthy();
    expect(within(codex).getByText("npx skills add wo658/redpact --skill redpact -a codex -g")).toBeTruthy();
    expect(within(codex).getByText("Installed in shop-api")).toBeTruthy();
    expect(within(codex).getByRole("button", { name: "Copy the Codex install command" })).toBeTruthy();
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
    expect(await within(runtime).findByText("v0.1.0")).toBeTruthy();
  });

  it("installs a newer build from the Version row and reloads once the runtime runs it", async () => {
    const mock = createMockClient();
    let running = "v0.1.0";
    let applied = 0;
    const reload = vi.fn();
    vi.stubGlobal("location", { ...window.location, reload });
    mount("app", {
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
    mount("app", {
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
    mount("app", {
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
    mount("app", {
      ...mock,
      getUpdate: async () => ({ current: "dev+abc", available: false, fromSource: true, updating: false }),
    });
    const version = await screen.findByRole("listitem", { name: "Version" });
    expect(await within(version).findByText(/Built from source/)).toBeTruthy();
    expect(within(version).queryByRole("button")).toBeNull();
  });
});
