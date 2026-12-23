import { expect, it } from "vitest";
import { definition, usedBy, type Service } from "./services";

const service = (name: string, rest: Partial<Service> = {}): Service => ({ name, state: "ready", ...rest });

it.each([
  ["nothing", [service("a"), service("b")], {}],
  [
    "several users in list order",
    [service("api", { uses: ["db"] }), service("web", { uses: ["db", "api"] })],
    { db: ["api", "web"], api: ["web"] },
  ],
  ["a variant under the service's own name", [service("api", { uses: ["stripe=sandbox"] })], { stripe: ["api"] }],
  ["a name every object has", [service("api", { uses: ["constructor"] })], { constructor: ["api"] }],
])("inverts uses: %s", (_, services, want) => {
  expect({ ...usedBy(services as Service[]) }).toEqual(want);
});

it.each([
  ["an image", { kind: "inline", provider: "container", image: "redis:7" }, "redis:7"],
  ["a Compose service", { kind: "compose", repo: "nudge", path: "compose.yml", composeService: "postgres" }, "nudge/compose.yml"],
  ["a renamed Compose service", { kind: "compose", repo: "nudge", path: "compose.yml", composeService: "db" }, "nudge/compose.yml · db"],
  ["a process", { kind: "inline", provider: "process" }, "Process"],
  ["an external service", { kind: "external", provider: "external", variants: [] }, "External"],
  ["an external service's variants", { kind: "external", variants: ["mock", "sandbox"] }, "External · mock, sandbox"],
])("defines %s", (_, rest, want) => {
  expect(definition(service("postgres", rest as Partial<Service>))).toBe(want);
});
