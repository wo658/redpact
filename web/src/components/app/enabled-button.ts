import { screen, waitFor } from "@testing-library/react";

// Merge and its neighbours stay disabled until the report and its runs are
// read, and a click before that does nothing. Tests wait as a person would.
export function findEnabledButton(name: string) {
  return waitFor(() => {
    const button = screen.getByRole("button", { name });
    if (button.hasAttribute("disabled")) {
      throw new Error(`The "${name}" button is still disabled`);
    }
    return button;
  });
}
