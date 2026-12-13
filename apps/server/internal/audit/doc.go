// Package audit owns the manager-only Audit Event history: the event-to-area
// registry and the list reads behind GET /audit-events and
// GET /audit-events/actors.
//
// The slice changes no business state and writes no business Audit Event,
// because auditing a successful read of the audit log would feed itself. A
// refused read is different: like every other slice's ExecuteRead, it records
// its denial ("audit.authorization_denied") under the shared read policy, so a
// Manager can see who tried to inspect the log and was turned away.
//
// It imports no other business slice; it may use platform/*, internal/auth,
// internal/response and the generated sqlc package only. The area map is
// therefore hand-kept here instead of deriving from the slices' constants.
package audit
