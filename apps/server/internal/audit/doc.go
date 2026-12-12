// Package audit owns the manager-only, read-only Audit Event history: the
// event-to-area registry and, later, the list query behind GET /audit-events.
//
// The slice is read-only. It writes no Audit Event and changes no business
// state, because auditing a read of the audit log would feed itself. Its
// requests are authenticated and authorized like any other read, but it never
// records the refusal either.
//
// It imports no other business slice; it may use platform/*, internal/auth,
// internal/response and the generated sqlc package only. The area map is
// therefore hand-kept here instead of deriving from the slices' constants.
package audit
