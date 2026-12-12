import { isConflictError } from "./unwrap";

/**
 * Orval names every mutation after its route; the Session-scoped ones are the
 * routes under /sales/service-sessions/{id}. Opening a Session
 * (postSalesServiceSessionsTakeaway, ...DineIn) has no id yet and never matches.
 */
const SESSION_SCOPED_MUTATION = /^(post|put|patch|delete)SalesServiceSessionsId/;

/**
 * The Session whose cached projection a refused command proves stale, or null.
 *
 * A Session is polled only while the kitchen still owes it units, and window
 * focus does not refetch, so a tab on an idle Session can hold a projection
 * another terminal has already changed (a merge above all, ADR-071). The 409
 * the server answers is the first news this tab gets; refetching the Session
 * then lets the pointer follow a merge instead of tapping into a dead Session.
 */
export function staleSessionId(
  error: unknown,
  variables: unknown,
  mutationKey: readonly unknown[] | undefined,
): string | null {
  if (!isConflictError(error)) return null;
  const name = mutationKey?.[0];
  if (typeof name !== "string" || !SESSION_SCOPED_MUTATION.test(name)) return null;
  if (typeof variables !== "object" || variables === null || !("id" in variables)) return null;
  const { id } = variables;
  return typeof id === "string" && id !== "" ? id : null;
}
