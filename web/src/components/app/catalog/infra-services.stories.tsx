import type { ReactNode } from "react";
import type { Meta, StoryObj } from "@storybook/react-vite";
import type { BaseApp } from "@/api/generated/checkout";
import type { Service } from "@/model/services";
import { AppRow, Services, type BaseAppVerb } from "./infra";

const running: BaseApp = {
  repoId: "r1",
  repo: "/src/nudge",
  state: "running",
  branch: "main",
  commit: "e4f8199a02",
  url: "http://127.0.0.1:32778",
};
const buildError = "the build exited with code 2:\nsrc/main.ts(14,3): error TS2304: Cannot find name 'port'.";
const brokenUpdate: BaseApp = { ...running, update: { commit: "91c02ab7de", state: "failed", detail: buildError } };

type Shown = { note?: string; app?: BaseApp; pending?: BaseAppVerb; refused?: BaseAppVerb };
// rows shows each app the way its name says, or running.
function rows(shown: Record<string, Shown> = {}): (row: Parameters<typeof AppRow>[0]) => ReactNode {
  return (row) => <AppRow key={row.service.name} {...row} {...(shown[row.service.name] ?? { app: running })} onAct={() => {}} />;
}
const app = (name: string, rest: Partial<Service> = {}): Service => ({ name, kind: "app", state: "ready", repo: name, ...rest });
const image = (name: string, value: string): Service => ({ name, kind: "inline", provider: "container", state: "ready", image: value });
const compose = (name: string, repo: string, composeService = name): Service => ({
  name,
  kind: "compose",
  state: "ready",
  repo,
  path: "compose.yml",
  composeService,
});
const nudge = [app("app", { repo: "nudge", uses: ["postgres"] }), compose("postgres", "nudge")];

const meta = {
  title: "Redpact/Infrastructure/Services",
  component: Services,
  tags: ["autodocs"],
  parameters: { layout: "fullscreen" },
  args: { services: nudge, renderApp: rows() },
} satisfies Meta<typeof Services>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
export const Empty: Story = { args: { services: [] } };

const states: Record<string, Shown> = {
  running: { app: running },
  updating: { app: { ...running, update: { commit: "91c02ab7de", state: "starting" } } },
  "update-failed": { app: brokenUpdate },
  "retry-refused": { app: brokenUpdate, refused: "retry" },
  starting: { app: { ...running, state: "starting", url: undefined } },
  stopped: { app: { ...running, state: "stopped" } },
  "start-pending": { app: { ...running, state: "stopped" }, pending: "start" },
  failed: { app: { ...running, state: "failed", detail: buildError } },
  "long-failure": { app: { ...running, state: "failed", detail: Array.from({ length: 30 }, (_, i) => "step " + (i + 1)).join("\n") } },
  "no-base": { app: { repoId: "r1", repo: "/src/docs", state: "failed", detail: "the repository has no base branch" } },
  checking: { note: "Checking…" },
  unreadable: { note: "Couldn’t read the base app." },
  "not-connected": { note: "Not connected" },
  shared: { note: "Same base app as running" },
};
export const AppStates: Story = {
  args: { services: Object.keys(states).map((name) => app(name, { repo: "nudge" })), renderApp: rows(states) },
};

export const FifteenServices: Story = {
  args: {
    services: [
      app("admin", { uses: ["api"] }),
      app("api", { uses: ["postgres", "stripe=sandbox"], source: "pin:v1.4" }),
      app("docs"),
      app("web", { uses: ["api"] }),
      app("worker", { uses: ["kafka", "postgres", "redis"] }),
      image("clickhouse", "clickhouse/clickhouse-server:25.8"),
      image("elasticsearch", "elasticsearch:9.1.2"),
      compose("kafka", "platform"),
      image("mailpit", "axllent/mailpit:v1.27"),
      image("minio", "minio/minio:latest"),
      compose("postgres", "platform", "db"),
      image("redis", "redis:7"),
      { name: "search-indexer", kind: "inline", provider: "process", state: "ready" },
      { name: "stripe", kind: "external", state: "ready", variants: ["mock", "sandbox"] },
      image("temporal", "temporalio/auto-setup:1.28"),
    ],
    renderApp: rows({ admin: states.stopped, api: { app: brokenUpdate }, docs: states["not-connected"], worker: states.starting }),
  },
};

export const DockerDown: Story = {
  args: { services: [nudge[0], { ...nudge[1], state: "down", detail: "Docker is not reachable" }] },
};

/** The page beside the sidebar in a window half a screen wide. */
export const HalfWindow: Story = {
  args: {
    services: [nudge[0], app("api", { uses: ["postgres", "stripe=sandbox"] }), app("failed"), ...nudge.slice(1)],
    renderApp: rows({ api: { app: { ...brokenUpdate, branch: "release/2026-winter" } }, failed: states.failed }),
  },
  decorators: [
    (Story) => (
      <div className="w-[435px] border-r">
        <Story />
      </div>
    ),
  ],
};
