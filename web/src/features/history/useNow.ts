import { useEffect, useState } from "react";

// useNow is the current time, moved on once a minute so "6m ago" stays true
// while the page is open.
export function useNow(): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 60_000);
    return () => window.clearInterval(id);
  }, []);
  return now;
}
