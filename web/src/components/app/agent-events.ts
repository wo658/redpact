// The page has one event stream, opened by watchInbox. What it says about
// agents is passed on here to the answers on screen.
const listeners = new Set<(id: string) => void>();

// announceAgent tells that an agent said something or ended. Without an ID
// any of them may have, as after the stream was down.
export function announceAgent(id = "") {
  listeners.forEach((notify) => notify(id));
}

// onAgent calls changed for one agent and returns a function that stops it.
export function onAgent(id: string, changed: () => void) {
  function listen(announced: string) {
    if (!announced || announced === id) {
      changed();
    }
  }
  listeners.add(listen);
  return () => {
    listeners.delete(listen);
  };
}
