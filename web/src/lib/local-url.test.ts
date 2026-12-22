import { afterEach, expect, it, vi } from "vitest";
import { localUrl } from "./local-url";

afterEach(() => vi.unstubAllGlobals());

it.each([
  ["127.0.0.1", "http://127.0.0.1:50001", "http://localhost:50001"],
  ["localhost", "http://localhost:50001/docs", "http://127.0.0.1:50001/docs"],
  ["localhost", "http://127.0.0.1:50001", "http://127.0.0.1:50001"],
  ["127.0.0.1", "http://192.168.0.5:50001", "http://192.168.0.5:50001"],
])("from %s, %s opens as %s", (own, url, want) => {
  vi.stubGlobal("location", { hostname: own });
  expect(localUrl(url)).toBe(want);
});
