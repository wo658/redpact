// jsdom has no layout, so it has no ResizeObserver. Like a browser's, this one
// reports once when it starts observing.
class LayoutlessResizeObserver implements ResizeObserver {
  constructor(private readonly report: ResizeObserverCallback) {}
  observe() {
    this.report([], this);
  }
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= LayoutlessResizeObserver;
