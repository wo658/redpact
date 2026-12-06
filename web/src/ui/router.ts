import { useSyncExternalStore } from "react";
import { parseRoute, routeHref, type Route } from "../model/route";

// The page is the URL hash (model/route.ts). Links are plain <a href> to
// routeHref(route); code that moves on its own calls navigate.

function subscribe(onChange: () => void) {
  window.addEventListener("hashchange", onChange);
  return () => window.removeEventListener("hashchange", onChange);
}

const hash = () => window.location.hash;

// useRoute answers the page the URL names, and follows it as it changes.
export function useRoute(): Route {
  return parseRoute(useSyncExternalStore(subscribe, hash, () => ""));
}

export function navigate(to: Route) {
  window.location.hash = routeHref(to);
}
