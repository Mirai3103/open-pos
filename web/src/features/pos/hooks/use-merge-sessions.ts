import * as React from "react";

export interface MergeSessions {
  isOpen: boolean;
  open: () => void;
  close: () => void;
}

/**
 * Whether Gộp bàn is open, bound to the Session it was opened on. When the
 * pointer moves (another terminal merged it, or the cashier switched) the
 * dialog is gone rather than left to merge a different Session, and it stops
 * blocking hotkeys with nothing on screen to explain why.
 */
export function useMergeSessions(activeSessionId: string | null): MergeSessions {
  const [openFor, setOpenFor] = React.useState<string | null>(null);

  if (openFor !== null && openFor !== activeSessionId) setOpenFor(null);

  return {
    isOpen: openFor !== null && openFor === activeSessionId,
    open: () => setOpenFor(activeSessionId),
    close: () => setOpenFor(null),
  };
}
