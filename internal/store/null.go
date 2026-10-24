// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import "database/sql"

// GainColumns returns the values of the four nullable ReplayGain columns a track row keeps, in
// the order playback's NewGain takes them.
//
// Parameters:
//   - columns: the track gain, track peak, album gain and album peak columns.
//
// Returns:
//   - trackGain: the track gain, or nil for NULL.
//   - trackPeak: the track peak, or nil for NULL.
//   - albumGain: the album gain, or nil for NULL.
//   - albumPeak: the album peak, or nil for NULL.
//
//nolint:nonamedreturns // Same-type returns need names.
func GainColumns(columns [4]sql.NullFloat64) (trackGain, trackPeak, albumGain, albumPeak *float64) {
	return nullFloat(columns[0]), nullFloat(columns[1]), nullFloat(columns[2]), nullFloat(columns[3])
}

// nullFloat returns a nullable column's value.
//
// Parameters:
//   - value: the column.
//
// Returns:
//   - *float64: the value, or nil for NULL.
func nullFloat(value sql.NullFloat64) *float64 {
	if !value.Valid {
		return nil
	}

	return &value.Float64
}
