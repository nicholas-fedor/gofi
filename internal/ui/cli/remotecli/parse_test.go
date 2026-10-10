// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remotecli

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseSeek covers absolute and relative positions in every accepted form, clamping at the
// start, and the forms that are rejected.
func TestParseSeek(t *testing.T) {
	t.Parallel()

	current := 90 * time.Second

	valid := []struct {
		arg  string
		want time.Duration
	}{
		{"75", 75 * time.Second},
		{"1:30", 90 * time.Second},
		{"1:02:03", time.Hour + 2*time.Minute + 3*time.Second},
		{"2m5s", 125 * time.Second},
		{"+10s", 100 * time.Second},
		{"-0:15", 75 * time.Second},
		{"-5m", 0},
	}

	for _, tt := range valid {
		t.Run(tt.arg, func(t *testing.T) {
			t.Parallel()

			got, err := ParseSeek(tt.arg, current)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	for _, arg := range []string{"", "+", "soon", "1:75", "1:2:3:4", "-1:-5", "1:x"} {
		t.Run("rejects "+arg, func(t *testing.T) {
			t.Parallel()

			_, err := ParseSeek(arg, current)
			require.ErrorIs(t, err, ErrBadPosition)
		})
	}
}

// TestParseVolume covers absolute and relative percentages, clamping, and a value that does
// not parse.
func TestParseVolume(t *testing.T) {
	t.Parallel()

	tests := []struct {
		arg  string
		want float64
	}{
		{"70", 0.7},
		{"70%", 0.7},
		{"+5", 0.55},
		{"-10", 0.4},
		{"150", 1},
		{"-80", 0},
	}

	for _, tt := range tests {
		got, err := ParseVolume(tt.arg, 0.5)
		require.NoError(t, err, tt.arg)
		assert.InDelta(t, tt.want, got, 1e-9, tt.arg)
	}

	_, err := ParseVolume("loud", 0.5)
	require.ErrorIs(t, err, ErrBadVolume)
}

// TestParseID covers a valid ID and the values that are rejected.
func TestParseID(t *testing.T) {
	t.Parallel()

	id, err := ParseID("12")
	require.NoError(t, err)
	assert.Equal(t, uint64(12), id)

	for _, arg := range []string{"0", "-1", "two"} {
		_, err = ParseID(arg)
		require.ErrorIs(t, err, ErrBadID, arg)
	}
}

// TestParseOffset covers signed and unsigned offsets and the values that are rejected.
func TestParseOffset(t *testing.T) {
	t.Parallel()

	// tests lists each argument and the offset it gives.
	tests := []struct {
		arg  string
		want int
	}{
		{"2", 2},
		{"+2", 2},
		{"-1", -1},
		{"0", 0},
	}

	for _, tt := range tests {
		got, err := ParseOffset(tt.arg)
		require.NoError(t, err, tt.arg)
		assert.Equal(t, tt.want, got, tt.arg)
	}

	for _, arg := range []string{"up", "1.5", "", "99999999999999999999"} {
		_, err := ParseOffset(arg)
		require.ErrorIs(t, err, ErrBadOffset, arg)
	}
}
