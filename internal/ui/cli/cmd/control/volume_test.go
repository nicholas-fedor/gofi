// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/control/mocks"
)

// TestSetVolume covers these cases:
//   - a relative volume reading the volume first.
//   - a volume that does not parse.
//   - a failed status call naming what failed.
func TestSetVolume(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	player := mocks.NewMockPlayer(t)
	player.EXPECT().Status(mock.Anything).Return(designStatus(), nil).Twice()
	player.EXPECT().Status(mock.Anything).Return(remote.Status{}, errWrite).Once()
	player.EXPECT().SetVolume(mock.Anything, mock.MatchedBy(func(v float64) bool {
		return v > 0.749 && v < 0.751
	})).Return(nil).Once()

	require.NoError(t, setVolume(ctx, player, "+5"))
	require.ErrorIs(t, setVolume(ctx, player, "loud"), errBadVolume)
	require.EqualError(t, setVolume(ctx, player, "50"), "volume: write refused")
}

// TestParseVolume covers these cases:
//   - absolute and relative percentages.
//   - clamping.
//   - a value that does not parse.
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
		got, err := parseVolume(tt.arg, 0.5)
		require.NoError(t, err, tt.arg)
		assert.InDelta(t, tt.want, got, 1e-9, tt.arg)
	}

	_, err := parseVolume("loud", 0.5)
	require.ErrorIs(t, err, errBadVolume)
}
