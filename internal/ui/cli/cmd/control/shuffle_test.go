// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/control/mocks"
)

// TestSetShuffle covers these cases:
//   - no argument flipping shuffle, which is on.
//   - on and off set as they are.
//   - an argument that is neither.
//   - a failed status call naming what failed.
func TestSetShuffle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	player := mocks.NewMockPlayer(t)
	player.EXPECT().Status(mock.Anything).Return(designStatus(), nil).Once()
	player.EXPECT().Status(mock.Anything).Return(remote.Status{}, errWrite).Once()
	player.EXPECT().SetShuffle(mock.Anything, false).Return(nil).Twice()
	player.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()

	require.NoError(t, setShuffle(ctx, player, nil), "no argument flips shuffle, which is on")
	require.NoError(t, setShuffle(ctx, player, []string{"off"}))
	require.NoError(t, setShuffle(ctx, player, []string{"on"}))
	require.ErrorIs(t, setShuffle(ctx, player, []string{"maybe"}), errBadShuffle)
	require.EqualError(t, setShuffle(ctx, player, nil), "shuffle: write refused")
}
