import type { StackService } from "@/api/generated/checkout";

export type Service = Pick<StackService, "name" | "state"> & Partial<StackService>;

/** usedBy names, for each service, the ones that use it. */
export function usedBy(services: Service[]): Record<string, string[]> {
  const users: Record<string, string[]> = Object.create(null);
  for (const { name, uses } of services) {
    for (const use of uses ?? []) {
      // An external service is used as name=variant.
      (users[use.split("=")[0]] ??= []).push(name);
    }
  }
  return users;
}

/** definition says what a service other than an app is, as its list defines it. */
export function definition(service: Service): string {
  if (service.kind === "compose") {
    const file = [service.repo, service.path].filter(Boolean).join("/");
    const renamed = service.composeService && service.composeService !== service.name;
    return renamed ? file + " · " + service.composeService : file;
  }
  if (service.kind === "external") {
    return service.variants?.length ? "External · " + service.variants.join(", ") : "External";
  }
  return service.image ?? (service.provider === "process" ? "Process" : "");
}
