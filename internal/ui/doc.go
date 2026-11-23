// SPDX-License-Identifier: AGPL-3.0-only

// Package ui holds every message a user can see: one plain-English line per
// step, and for every problem a "what happened" plus a "what you can do" line
// and a documented exit code (docs/ARCHITECTURE.md, "Errors and exit codes").
//
// It has no way to format key material; the safety number is the only value
// derived from secrets that it ever prints. Arrives in Phase 1.
package ui
