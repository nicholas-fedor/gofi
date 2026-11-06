// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/control/mocks"
)

// TestSeek covers these cases:
//   - a relative seek reading the position first.
//   - a position that does not parse.
//   - a failed status call naming what failed.
func TestSeek(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	player := mocks.NewMockPlayer(t)
	player.EXPECT().Status(mock.Anything).Return(designStatus(), nil).Twice()
	player.EXPECT().Status(mock.Anything).Return(remote.Status{}, errWrite).Once()
	player.EXPECT().Seek(mock.Anything, 51*time.Second).Return(nil).Once()

	require.NoError(t, seek(ctx, player, "-10s"))
	require.ErrorIs(t, seek(ctx, player, "soon"), errBadPosition)
	require.EqualError(t, seek(ctx, player, "1:00"), "seek: write refused")
}

// TestParseSeek covers these cases:
//   - absolute and relative positions in every accepted form.
//   - clamping at the start.
//   - the forms that are rejected, among them clocks past the longest Duration, about 292
//     years, which would otherwise wrap.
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
		{"2562047:47:16", 2562047*time.Hour + 47*time.Minute + 16*time.Second},
		// A step past the longest duration stops there, at the end, rather than wrapping.
		{"+2562047:47:16", time.Duration(math.MaxInt64)},
	}

	for _, tt := range valid {
		t.Run(tt.arg, func(t *testing.T) {
			t.Parallel()

			got, err := parseSeek(tt.arg, current)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	for _, arg := range []string{
		"", "+", "soon", "1:75", "1:2:3:4", "-1:-5", "1:x", "1:+5", "2562047:47:17", "153722867280912931:00",
	} {
		t.Run("rejects "+arg, func(t *testing.T) {
			t.Parallel()

			_, err := parseSeek(arg, current)
			require.ErrorIs(t, err, errBadPosition)
		})
	}
}
