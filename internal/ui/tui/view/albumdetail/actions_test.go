// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail/mocks"
)

// TestActionsWaitForTracks covers playing and adding doing nothing while the tracks load, so no
// controller call is made with an empty album.
func TestActionsWaitForTracks(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, mocks.NewMockControls(t))

	assert.Nil(t, s.play())
	assert.Nil(t, s.addTrack())
	assert.Nil(t, s.addAlbum())
}

// TestPlayFailureReports covers a refused play coming back through the caller's call with the
// controller's error.
func TestPlayFailureReports(t *testing.T) {
	t.Parallel()

	ctrl := mocks.NewMockControls(t)
	ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(errDetailGone).Once()

	msg, ok := loaded(t, ctrl, 15).play()().(failedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errDetailGone)
}

// TestAddFailureReports covers a refused add coming back through the caller's call.
func TestAddFailureReports(t *testing.T) {
	t.Parallel()

	ctrl := mocks.NewMockControls(t)
	ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(errDetailGone).Once()

	msg, ok := loaded(t, ctrl, 15).addAlbum()().(failedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errDetailGone)
}
