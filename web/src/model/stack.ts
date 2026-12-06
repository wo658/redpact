import { messages } from "./messages";
import type { ServiceState, StackService } from "../api/types";

// Down services come before starting ones: they need someone, starting ones
// usually only need time.
const urgency: Record<ServiceState, number> = { down: 0, starting: 1, ready: 2 };

// stackHealth counts ready services and names the ones that are not, most
// urgent first.
export function stackHealth(services: StackService[]): { ready: number; total: number; attention: string[] } {
  const attention = services
    .filter((s) => s.state !== "ready")
    .toSorted((a, b) => urgency[a.state] - urgency[b.state])
    .map((s) => s.name);
  return { ready: services.length - attention.length, total: services.length, attention };
}

// infraStatus is the word the sidebar shows beside Infra: down services
// first, since they need someone; null when every service is ready, or
// there are none.
export function infraStatus(services: StackService[]): { word: string; tone: "warn" | "fail" } | null {
  const down = services.filter((s) => s.state === "down").length;
  if (down > 0) {
    return { word: `${down} down`, tone: "fail" };
  }
  if (services.some((s) => s.state === "starting")) {
    return { word: "starting", tone: "warn" };
  }
  return null;
}

// A piece of a service's line; mono for names a person would type.
export interface Part {
  text: string;
  mono?: boolean;
}

// serviceParts says what a service is, in pieces the page joins with " · ":
// where it comes from, then what it offers or uses, how many copies run, and
// why it is starting. A down service's reason is the page's banner.
export function serviceParts(s: StackService): Part[] {
  const parts: Part[] = [...sourceParts(s)];
  if (s.variants.length > 0) {
    parts.push({ text: `Variants ${s.variants.join(", ")}` });
  }
  if (s.uses.length > 0) {
    parts.push({ text: `Uses ${s.uses.join(", ")}` });
  }
  const running = s.instances.filter((i) => i.state === "running").length;
  if (running > 0) {
    parts.push({ text: `${running} running` });
  }
  if (s.state === "starting" && s.detail) {
    parts.push({ text: s.detail });
  }
  return parts;
}

function sourceParts(s: StackService): Part[] {
  switch (s.kind) {
    case "compose": {
      const parts: Part[] = [{ text: [s.repo, s.path].filter(Boolean).join("/"), mono: true }];
      if (s.composeService && s.composeService !== s.name) {
        parts.push({ text: `service ${s.composeService}` });
      }
      return parts;
    }
    case "external":
      return [{ text: "external", mono: true }];
    case "app": {
      const parts: Part[] = [{ text: `App of ${s.repo ?? s.name}` }];
      if (s.source && s.source !== "base") {
        parts.push({ text: s.source, mono: true });
      }
      return parts;
    }
    default:
      return [{ text: s.image || s.provider || "inline", mono: true }];
  }
}

// engineDown is why the project's containers cannot run, or null when
// they can. Only a service that needs Docker is ever down.
export function engineDown(services: StackService[]): string | null {
  const down = services.find((s) => s.state === "down");
  if (!down) {
    return null;
  }
  return down.detail || messages.stack.dockerIsNotReachable;
}
