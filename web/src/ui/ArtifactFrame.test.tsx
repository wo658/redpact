import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { ArtifactFrame } from "./ArtifactFrame";

afterEach(cleanup);

describe("ArtifactFrame", () => {
  it("shows an agent's page in a frame that may run nothing, under a bar", () => {
    render(<ArtifactFrame title="Report by claude, version 1" src="/reports/co-1/v1/" meta={<span>v1</span>} />);
    const frame = screen.getByTitle("Report by claude, version 1");
    expect(frame.tagName).toBe("IFRAME");
    expect(frame.getAttribute("sandbox")).toBe("");
    expect(frame.getAttribute("src")).toBe("/reports/co-1/v1/");
    expect(screen.getByRole("region", { name: "Report by claude, version 1" })).toBeTruthy();
    expect(screen.getByText("v1")).toBeTruthy();
    const open = screen.getByRole("link", { name: "Open in a new window" });
    expect(open.getAttribute("href")).toBe("/reports/co-1/v1/");
    expect(open.getAttribute("rel")).toContain("noopener");
  });

  it("takes inline HTML, which has no address to open", () => {
    render(<ArtifactFrame title="Architecture" srcDoc="<p>diagram</p>" height={320} />);
    const frame = screen.getByTitle("Architecture");
    expect(frame.getAttribute("srcdoc")).toBe("<p>diagram</p>");
    expect(screen.queryByRole("link", { name: "Open in a new window" })).toBeNull();
  });
});
