// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/control/mocks"
)

// TestSetRepeat covers these cases:
//   - a mode sent to the running gofi.
//   - a mode that does not parse.
//   - a failed call naming what failed.
func TestSetRepeat(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	player := mocks.NewMockPlayer(t)
	player.EXPECT().SetRepeat(mock.Anything, playback.RepeatOne).Return(nil).Once()
	player.EXPECT().SetRepeat(mock.Anything, playback.RepeatAll).Return(errWrite).Once()

	require.NoError(t, setRepeat(ctx, player, "one"))
	require.ErrorIs(t, setRepeat(ctx, player, "twice"), remote.ErrUnknownRepeat)
	require.EqualError(t, setRepeat(ctx, player, "all"), "repeat: write refused")
}
