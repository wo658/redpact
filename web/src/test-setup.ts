// jsdom has no layout, so it lacks scrolling APIs.
if (!Element.prototype.scrollTo) {
  Element.prototype.scrollTo = () => {};
}

// Nor does it observe sizes, which the SDK's Radix-based controls ask for.
if (!globalThis.ResizeObserver) {
  globalThis.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  };
}
