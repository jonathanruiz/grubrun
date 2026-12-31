import { useEffect, useState } from "react";

export interface Countdown {
  // Milliseconds until expiresAt, never below 0. Undefined when there is no
  // valid expiresAt to count down to.
  remainingMs: number | undefined;
  // Whether expiresAt has passed.
  closed: boolean;
}

// How often the countdown updates.
const TICK_MS = 1000;

// useCountdown counts down to expiresAt, an ISO 8601 time such as the
// server's RFC 3339 UTC strings, updating every second. It stops ticking
// once the time has passed.
export function useCountdown(expiresAt: string | undefined): Countdown {
  const [now, setNow] = useState(() => Date.now());
  const expiry = expiresAt ? Date.parse(expiresAt) : NaN;

  useEffect(() => {
    if (Number.isNaN(expiry)) return;
    const tick = () => {
      const current = Date.now();
      setNow(current);
      if (current >= expiry) clearInterval(id);
    };
    const id = setInterval(tick, TICK_MS);
    return () => clearInterval(id);
  }, [expiry]);

  if (Number.isNaN(expiry)) {
    return { remainingMs: undefined, closed: false };
  }
  const remainingMs = Math.max(0, expiry - now);
  return { remainingMs, closed: remainingMs === 0 };
}
