/** Whether the Shift screen is replaced by its load error. */
export function showsShiftLoadError(isError: boolean, shift: unknown): boolean {
  return isError && shift === undefined;
}
