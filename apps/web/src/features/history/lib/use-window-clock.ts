import { useCallback, useEffect, useState } from "react";
import { msUntilNextLocalDay } from "./period";

/** Slack past midnight so the re-cut lands in the new day even if the timer fires early. */
const ROLLOVER_SLACK_MS = 1_000;

/**
 * The instant a tab cuts its period window against. It is read once, re-read
 * when the caller re-cuts (on a filter change), and re-read at local midnight,
 * so a tab left open overnight moves "Hôm nay" to the new day by itself.
 * Never reading the clock during render keeps the query key stable.
 */
export function useWindowClock(): [now: Date, recut: () => void] {
  const [now, setNow] = useState<Date>(() => new Date());
  useEffect(() => {
    const timer = setTimeout(() => setNow(new Date()), msUntilNextLocalDay(now) + ROLLOVER_SLACK_MS);
    return () => clearTimeout(timer);
  }, [now]);
  const recut = useCallback(() => setNow(new Date()), []);
  return [now, recut];
}
