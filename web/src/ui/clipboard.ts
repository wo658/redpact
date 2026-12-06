// copyText puts text on the clipboard. Without clipboard access (an
// insecure origin, a denied permission) the promise rejects.
export function copyText(text: string): Promise<void> {
  return navigator.clipboard?.writeText(text) ?? Promise.reject(new Error("no clipboard"));
}
