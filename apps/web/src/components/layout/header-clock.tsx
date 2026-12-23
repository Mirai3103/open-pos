import * as React from "react"
import { Clock } from "lucide-react"

/**
 * Isolated 1 Hz clock. Keeping the interval in its own component means the
 * header shell (nav, inbox badge, controls) does not re-render every second.
 */
export function HeaderClock({ variant = "pos" }: { variant?: "pos" | "auth" }) {
  const [time, setTime] = React.useState("")
  const [date, setDate] = React.useState("")

  React.useEffect(() => {
    const update = () => {
      const now = new Date()
      setTime(
        variant === "auth"
          ? now.toLocaleTimeString("vi-VN", { hour12: false })
          : now.toLocaleTimeString("vi-VN", {
              hour: "2-digit",
              minute: "2-digit",
              second: "2-digit",
            })
      )
      if (variant === "auth") {
        setDate(
          now.toLocaleDateString("vi-VN", {
            weekday: "short",
            day: "2-digit",
            month: "2-digit",
            year: "numeric",
          })
        )
      }
    }
    update()
    const timer = setInterval(update, 1000)
    return () => clearInterval(timer)
  }, [variant])

  if (variant === "auth") {
    return (
      <div className="hidden flex-col items-end rounded-xl border border-border bg-card px-3 py-1.5 shadow-xs sm:flex">
        <span className="font-mono text-xs font-bold tracking-tight text-foreground">
          {time || "--:--:--"}
        </span>
        <span className="text-3xs font-medium text-muted-foreground">{date || "--/--/----"}</span>
      </div>
    )
  }

  return (
    <div className="hidden sm:flex items-center gap-2 rounded-lg bg-muted px-3 py-1.5">
      <Clock className="h-4 w-4 text-muted-foreground" />
      <span className="text-sm font-semibold font-mono tracking-wide text-foreground">
        {time || "--:--:--"}
      </span>
    </div>
  )
}
