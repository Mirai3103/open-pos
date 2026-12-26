import { useEffect, useState } from "react";
import { currentDate, dateKey } from "./period";

/** Re-renders just after local midnight so open report tabs advance their preset range. */
export function useMidnightRollover(): void {
  const [day, setDay] = useState(() => dateKey(currentDate()));
  useEffect(() => {
    const now = currentDate();
    const next = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
    const id = setTimeout(
      () => setDay(dateKey(currentDate())),
      next.getTime() - now.getTime() + 1000,
    );
    return () => clearTimeout(id);
  }, [day]);
}
