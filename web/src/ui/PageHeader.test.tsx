import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Bot, Database, History, ListChecks } from "lucide-react";
import { afterEach, describe, expect, it } from "vitest";
import { type HeaderNav, HeaderNavContext } from "./HeaderNav";
import { PageHeader } from "./PageHeader";
import { StateBadge, StateDot } from "./StateBadge";

afterEach(cleanup);

describe("PageHeader", () => {
  it("titles the page, with its controls on the right", () => {
    render(
      <PageHeader title="History">
        <button type="button">shop-api</button>
      </PageHeader>,
    );
    expect(screen.getByRole("heading", { level: 1, name: "History" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "shop-api" }).closest(".ph-actions")).toBeTruthy();
  });

  // One toolbar row, as Xcode's: the name on the left, the view switch in
  // the middle, the tools on the right. Tabs never sit with the tools.
  it("puts the view switch in the middle, apart from the tools", () => {
    render(
      <PageHeader title="Agents" views={<nav aria-label="Views" />}>
        <button type="button">Refresh</button>
      </PageHeader>,
    );
    const header = screen.getByRole("banner");
    const parts = Array.from(header.children).map((el) => el.className);
    expect(parts).toEqual(["ph-text", "ph-views", "ph-actions"]);
    expect(screen.getByRole("navigation", { name: "Views" }).closest(".ph-views")).toBeTruthy();
  });

  it("keeps the middle when a page has no views, so the tools stay right", () => {
    render(<PageHeader title="Set up" />);
    const parts = Array.from(screen.getByRole("banner").children).map((el) => el.className);
    expect(parts).toEqual(["ph-text", "ph-views", "ph-actions"]);
  });
});

describe("StateBadge and StateDot", () => {
  it.each([
    ["pass", "secondary"],
    ["fail", "danger"],
    ["warn", "secondary"],
    ["run", "info"],
    ["idle", "secondary"],
    ["busy", "warning"],
    ["caution", "warning"],
    ["draft", "discovery"],
  ] as const)("draws %s as the SDK's %s", (tone, color) => {
    render(<StateBadge label="State" tone={tone} />);
    expect(screen.getByText("State").closest("[data-color]")?.getAttribute("data-color")).toBe(color);
  });

  it("names a dot's state", () => {
    render(<StateDot label="Blocked" tone="fail" />);
    expect(screen.getByRole("img", { name: "Blocked" }).className).toBe("state-dot tone-fail");
  });
});

describe("PageHeader with the shell's pages", () => {
  const nav: HeaderNav = {
    pages: [
      { label: "History", icon: History, href: "#/history", current: false },
      { label: "Agents", icon: Bot, href: "#/agents", current: false },
      { label: "Infra", icon: Database, href: "#/infra", current: true, word: "1 down" },
      { label: "Set up", icon: ListChecks, href: "#/setup", current: false },
    ],
    work: [],
  };

  // The left end is the same chip on every page: where you are, and a menu
  // of the pages beside it, so the sidebar can stay folded.
  it("makes the title a chip that moves between the pages", async () => {
    render(
      <HeaderNavContext.Provider value={nav}>
        <PageHeader title="Infra" />
      </HeaderNavContext.Provider>,
    );
    const h1 = screen.getByRole("heading", { level: 1, name: "Infra" });
    fireEvent.keyDown(within(h1).getByRole("button", { name: "Infra" }), { key: "Enter" });
    const items = await screen.findAllByRole("menuitem");
    expect(items.map((i) => i.textContent)).toEqual(["History", "Agents", "Infra1 down", "Set up"]);
    expect(items.map((i) => i.getAttribute("href"))).toEqual(["#/history", "#/agents", "#/infra", "#/setup"]);
    expect(items[2].getAttribute("aria-current")).toBe("page");
  });

  it("follows the chip with the page's trail", () => {
    render(
      <HeaderNavContext.Provider value={{ ...nav, pages: nav.pages.map((p) => ({ ...p, current: p.label === "Set up" })) }}>
        <PageHeader title="Set up" trail="shop-api" />
      </HeaderNavContext.Provider>,
    );
    const h1 = screen.getByRole("heading", { level: 1 });
    expect(within(h1).getByRole("button", { name: "Set up" })).toBeTruthy();
    expect(h1.textContent).toBe("Set up / shop-api");
  });

  // A page that is none of the four, such as Get started, keeps its name.
  it("keeps a plain title on a page the menu does not list", () => {
    render(
      <HeaderNavContext.Provider value={{ ...nav, pages: nav.pages.map((p) => ({ ...p, current: false })) }}>
        <PageHeader title="Get started" />
      </HeaderNavContext.Provider>,
    );
    expect(screen.getByRole("heading", { level: 1, name: "Get started" })).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });
});
