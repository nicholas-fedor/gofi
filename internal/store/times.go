// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import "time"

// SecondsOf returns a time as a column of Unix seconds keeps it, with 0 for the zero time.
//
// Parameters:
//   - at: the time.
//
// Returns:
//   - int64: the Unix seconds, or 0.
func SecondsOf(at time.Time) int64 {
	if at.IsZero() {
		return 0
	}

	return at.Unix()
}

// TimeOf returns the time a column of Unix seconds keeps, with the zero time for 0.
//
// Parameters:
//   - seconds: the Unix seconds, or 0 when unknown.
//
// Returns:
//   - [time.Time]: the time, or the zero time.
func TimeOf(seconds int64) time.Time {
	if seconds == 0 {
		return time.Time{}
	}

	return time.Unix(seconds, 0)
}
