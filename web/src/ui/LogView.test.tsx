import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LogView } from "./LogView";

afterEach(cleanup);

describe("LogView", () => {
  it("numbers each line, from where the excerpt starts", () => {
    render(<LogView label="unit log" lines={["start", "ok", "end"]} first={8} />);
    const log = screen.getByLabelText("unit log");
    expect(log.tagName).toBe("PRE");
    expect(log.textContent).toBe(" 8 start\n 9 ok\n10 end\n");
  });

  it("marks the failing lines as one group", () => {
    render(<LogView label="excerpt" lines={["a", "b", "c", "d"]} marked={{ from: 2, to: 3 }} markLabel="Failing assertion" />);
    const group = screen.getByRole("group", { name: "Failing assertion" });
    expect(group.textContent).toBe("› 2 b\n› 3 c\n");
    expect(group.querySelectorAll(".hl")).toHaveLength(2);
  });

  it("drops terminal escape sequences such as colors", () => {
    const line = "\u001b[32m✓\u001b[39m tools/a.test.ts \u001b[2m(\u001b[22m\u001b[2m6 tests\u001b[22m\u001b[2m)\u001b[22m\u001b[K";
    render(<LogView label="log" lines={[line, "\u001b]8;;https://x.test\u0007link\u001b]8;;\u0007"]} />);
    expect(screen.getByLabelText("log").textContent).toBe("1 ✓ tools/a.test.ts (6 tests)\n2 link\n");
  });

  it("splits text into lines, without an empty last line", () => {
    render(<LogView label="log" text={"one\ntwo\n"} />);
    expect(screen.getByLabelText("log").textContent).toBe("1 one\n2 two\n");
  });
});
