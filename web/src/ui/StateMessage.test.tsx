import { Button } from "@openai/apps-sdk-ui/components/Button";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppOffline } from "./AppOffline";
import { StateMessage } from "./StateMessage";

afterEach(cleanup);

describe("StateMessage", () => {
  it("says a list is empty in a quiet tone", () => {
    render(<StateMessage title="Nothing to review" />);
    const title = screen.getByRole("heading", { name: "Nothing to review" });
    expect(title.tagName).toBe("H2");
    // The design's empty state: a grey 48px tile holding the icon.
    expect(document.querySelector(".state > .state-icon > svg")).toBeTruthy();
  });

  it("says what failed, with what to do", () => {
    render(
      <StateMessage
        kind="error"
        title="Could not load the report"
        description="The runtime answered 500."
        action={<Button color="secondary">Try again</Button>}
      />,
    );
    expect(screen.getByRole("heading", { name: "Could not load the report" })).toBeTruthy();
    expect(screen.getByText("The runtime answered 500.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
    // Red is kept for what blocks a merge; a load error is grey.
    expect(document.querySelector(".state-icon.is-danger")).toBeNull();
  });
});

describe("AppOffline", () => {
  it("says the runtime is not reachable and tries again", () => {
    const retry = vi.fn();
    render(<AppOffline onRetry={retry} />);
    expect(screen.getByRole("heading", { level: 1, name: "Can't reach the Redpact runtime" })).toBeTruthy();
    expect(screen.getByText("redpact serve")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(retry).toHaveBeenCalledOnce();
  });
});
