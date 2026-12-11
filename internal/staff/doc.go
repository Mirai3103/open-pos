// Package staff owns Staff Identity administration: creating, updating,
// enabling, disabling, re-roling and PIN-resetting staff, and the two staff
// reads. Its commands run on the shared command pipeline (ADR-070), so each one
// reloads the actor's authority and checks the Manager's own PIN inside its
// transaction, commits a denial as evidence, writes one Audit Event per change,
// and keeps every PIN out of fingerprints, audit details and stored results.
package staff
