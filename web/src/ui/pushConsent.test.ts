import { afterEach, describe, expect, it, vi } from "vitest";
import { consentToPush, forgetPush, pushConsented, pushConsents } from "./pushConsent";

function memoryStorage() {
  const values = new Map<string, string>();
  return {
    getItem: (k: string) => values.get(k) ?? null,
    setItem: (k: string, v: string) => void values.set(k, v),
  };
}

describe("push consent", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("is kept per repository and remote", () => {
    vi.stubGlobal("localStorage", memoryStorage());
    expect(pushConsented("/repo", "git@github.com:acme/shop.git")).toBe(false);
    consentToPush("/repo", "git@github.com:acme/shop.git");
    expect(pushConsented("/repo", "git@github.com:acme/shop.git")).toBe(true);
    // A changed origin, or another repository, asks again.
    expect(pushConsented("/repo", "git@github.com:someone/shop.git")).toBe(false);
    expect(pushConsented("/other", "git@github.com:acme/shop.git")).toBe(false);
  });

  it("lists the yeses and forgets one, so its next pull request asks again", () => {
    vi.stubGlobal("localStorage", memoryStorage());
    consentToPush("/shop", "git@github.com:acme/shop.git");
    consentToPush("/web", "git@github.com:acme/web.git");
    expect(pushConsents()).toEqual([
      { repo: "/shop", remote: "git@github.com:acme/shop.git" },
      { repo: "/web", remote: "git@github.com:acme/web.git" },
    ]);
    forgetPush("/shop", "git@github.com:acme/shop.git");
    expect(pushConsented("/shop", "git@github.com:acme/shop.git")).toBe(false);
    expect(pushConsents()).toEqual([{ repo: "/web", remote: "git@github.com:acme/web.git" }]);
  });

  it("asks every time when the browser keeps nothing", () => {
    vi.stubGlobal("localStorage", {
      getItem: () => {
        throw new Error("denied");
      },
      setItem: () => {
        throw new Error("denied");
      },
    });
    consentToPush("/repo", "r");
    expect(pushConsented("/repo", "r")).toBe(false);
  });
});
