// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Level is one value of the server's loudness analysis of a track, such as its gain in dB or its
// peak, which the server sends as a number or as a numeric string.
type Level struct {
	// Value is the value, or 0 when the server did not send one.
	Value float64
	// Known reports whether the server sent a value.
	Known bool
}

// Get returns the value, for the gain data of a track.
//
// Returns:
//   - *float64: the value, or nil when the server did not send one.
func (l *Level) Get() *float64 {
	if !l.Known {
		return nil
	}

	return new(l.Value)
}

// UnmarshalJSON accepts a number, a numeric string or null. A value that is not a number counts
// as not sent, so one odd value cannot fail a whole listing.
//
// Parameters:
//   - raw: the JSON value.
//
// Returns:
//   - error: always nil.
func (l *Level) UnmarshalJSON(raw []byte) error {
	text := string(raw)

	var quoted string

	if json.Unmarshal(raw, &quoted) == nil {
		text = quoted
	}

	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)

	*l = Level{Value: value, Known: err == nil}

	if !l.Known {
		l.Value = 0
	}

	return nil
}
