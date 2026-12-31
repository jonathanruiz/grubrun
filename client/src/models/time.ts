// Formatting for a run's deadline. The server sends times in UTC; these show
// them in the viewer's own timezone (or timeZone, for tests).

// formatCloseTime renders when a run closes, e.g. "6:30 PM EST", adding the
// weekday when it isn't today, e.g. "Thu 6:30 PM EST", since a run can stay
// open for up to 24 hours.
export function formatCloseTime(
  closesAt: Date,
  now: Date = new Date(),
  timeZone?: string,
): string {
  const dayOf = (d: Date) =>
    new Intl.DateTimeFormat("en-CA", { timeZone, dateStyle: "short" }).format(d);
  const sameDay = dayOf(closesAt) === dayOf(now);
  return new Intl.DateTimeFormat(undefined, {
    timeZone,
    weekday: sameDay ? undefined : "short",
    hour: "numeric",
    minute: "2-digit",
    timeZoneName: "short",
  }).format(closesAt);
}

// formatRemaining renders a duration as a clock, rounded down to the second:
// "4:05" under an hour, "1:04:05" from an hour up.
export function formatRemaining(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${m}:${pad(s)}`;
}
