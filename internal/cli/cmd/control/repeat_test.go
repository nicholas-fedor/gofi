// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/cmd/control/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestSetRepeat covers these cases:
//   - a mode sent to the running gofi.
//   - a mode that does not parse.
//   - a failed call, whose error says what failed.
func TestSetRepeat(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	player := mocks.NewMockPlayer(t)
	player.EXPECT().SetRepeat(mock.Anything, queue.RepeatOne).Return(nil).Once()
	player.EXPECT().SetRepeat(mock.Anything, queue.RepeatAll).Return(errWrite).Once()

	require.NoError(t, setRepeat(ctx, player, "one"))
	require.EqualError(t, setRepeat(ctx, player, "twice"), `repeat: unknown repeat mode: "twice"`)
	require.EqualError(t, setRepeat(ctx, player, "all"), "repeat: write refused")
}
