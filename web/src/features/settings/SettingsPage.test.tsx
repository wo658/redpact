import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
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

function mount(tab: SettingsTab = "repository") {
  render(
    <ClientProvider client={createMockClient()}>
      <SettingsPage project={commerce} repos={repos} tab={tab} signIn={SignIn} />
    </ClientProvider>,
  );
}

describe("SettingsPage", () => {
  afterEach(() => {
    cleanup();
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
});
