import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { Tree } from "./navigation";
import { ReportDocument } from "./report-document";
import type { Read } from "./resource";

afterEach(cleanup);

const tree = { checkoutId: "c1", repoId: "r1", repo: "web", branch: "feat/login" } as Tree;
type Props = Parameters<typeof ReportDocument>[0];

const read = vi.fn(async () => ({
  total: 1,
  files: [{ path: "login.ts", status: "modified", old: ["a"], new: ["b"] }],
})) as unknown as Read;

function report(props: Partial<Props> = {}) {
  const facts = { files: { changed: 1 }, commits: [] } as unknown as Props["facts"];
  return <ReportDocument text="<p>Why</p>" version={1} state="review" facts={facts} tree={tree} read={read} open={vi.fn()} {...props} />;
}

async function frame() {
  return (await screen.findByTitle("Work report")) as HTMLIFrameElement;
}

it("does not load the report again as its merge moves on", async () => {
  const { rerender } = render(report());
  const shown = await frame();
  const before = shown.getAttribute("srcdoc");
  expect(before).toContain("login.ts");
  const later = { files: { changed: 0 }, commits: [] } as unknown as Props["facts"];
  rerender(report({ state: "merging" }));
  rerender(report({ state: "merged", facts: later, read: undefined }));
  expect(await frame()).toBe(shown);
  expect(shown.getAttribute("srcdoc")).toBe(before);
});

it.each([
  { name: "a new version", props: { version: 2, text: "<p>Now</p>" } },
  { name: "another worktree", props: { tree: { ...tree, checkoutId: "c2" }, text: "<p>Now</p>" } },
])("loads $name", async ({ props }) => {
  const { rerender } = render(report());
  await frame();
  rerender(report(props));
  await waitFor(async () => expect((await frame()).getAttribute("srcdoc")).toContain("<p>Now</p>"));
});

it("opens at the height it last had instead of clipped", async () => {
  const { unmount } = render(report({ tree: { ...tree, checkoutId: "tall" } }));
  const shown = await frame();
  act(() => {
    window.dispatchEvent(
      new MessageEvent("message", { source: shown.contentWindow, origin: "null", data: { redpact: "report-height", height: 1214 } }),
    );
  });
  expect(shown.style.height).toBe("1214px");
  unmount();
  render(report({ tree: { ...tree, checkoutId: "tall" } }));
  expect((await frame()).style.height).toBe("1214px");
});
