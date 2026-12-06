// A build talks to the runtime that embeds it. The dev server runs on mock
// data unless VITE_API=http; VITE_API=mock forces the mock in a build.
export function usesRuntime(env: { PROD: boolean; VITE_API?: string }): boolean {
  return env.VITE_API === "http" || (env.PROD && env.VITE_API !== "mock");
}
