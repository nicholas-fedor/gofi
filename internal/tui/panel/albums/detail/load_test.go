// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// TestDetailLoad covers the request asking the album's source for its own Ref under the lineup's
// generation, and dropping the tracks loaded so far until the answer arrives.
func TestDetailLoad(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)
	s.list.Pos.Cursor = 4

	lineup := lineupOf(s)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	lineup.ctx, lineup.gen = ctx, 2 //nolint:fatcontext // The next generation runs under a context the test ended.
	browser := &detailBrowser{err: nil, tracks: library.DetailTracks(), asked: nil}

	listFrom(s, browser)

	cmd := s.Load()

	assert.False(t, s.list.Loaded, "the tracks loaded so far are dropped")
	assert.Empty(t, s.list.Tracks)
	assert.Equal(t, 0, s.list.Pos.Cursor)
	assert.Equal(t, uint64(2), s.list.Gen)

	msg, ok := cmd().(tracksMsg)
	require.True(t, ok)

	assert.Equal(t, []string{"mezzanine"}, browser.asked)
	require.ErrorIs(t, msg.err, context.Canceled, "the request runs under the generation's context")
	assert.Equal(t, source.LocalKey, msg.key)
	assert.Equal(t, "mezzanine", msg.ref)
	assert.Equal(t, uint64(2), msg.gen)
}

// TestDetailUpdateLandsTheOpenAlbum covers only the answer for the open album in the latest generation
// landing, and its outcome setting the source's status.
func TestDetailUpdateLandsTheOpenAlbum(t *testing.T) {
	t.Parallel()

	s, lineup := newDetail(t, viewmocks.NewMockPlayer(t))
	lineup.gen = 2

	listFrom(s, &detailBrowser{err: nil, tracks: nil, asked: nil})
	s.Load()

	// tests lists answers that land or are dropped.
	tests := []struct {
		name string
		msg  tracksMsg
		want bool
	}{
		{"older generation", tracksMsg{err: nil, key: source.LocalKey, ref: "mezzanine", tracks: nil, gen: 1}, false},
		{"other album", tracksMsg{err: nil, key: source.LocalKey, ref: "dummy", tracks: nil, gen: 2}, false},
		{"other source", tracksMsg{err: nil, key: "subsonic:3", ref: "mezzanine", tracks: nil, gen: 2}, false},
		{"open album", tracksMsg{
			err: nil, key: source.LocalKey, ref: "mezzanine", tracks: library.DetailTracks(), gen: 2,
		}, true},
	}

	for _, tt := range tests {
		assert.True(t, s.Update(tt.msg), tt.name)
		assert.Equal(t, tt.want, len(lineup.reports) == 1, tt.name)
	}

	assert.True(t, s.list.Loaded)
	assert.Len(t, s.list.Tracks, 11)
	assert.Equal(t, []report{{err: nil, key: source.LocalKey, gen: 2}}, lineup.reports)
}

// TestDetailUpdateLandsOnTrack covers a detail opened on a track. The cursor goes to the track
// once the tracks load, scrolled into view, and to the first track where the album lacks it. A
// later load of the same detail starts from the first track.
func TestDetailUpdateLandsOnTrack(t *testing.T) {
	t.Parallel()

	tracks := library.DetailTracks()

	// tests lists each track the detail opens on with where the cursor ends up.
	tests := []struct {
		// name names the case.
		name string
		// track is the Ref the detail opens on.
		track string
		// cursor is where the cursor ends up.
		cursor int
	}{
		{name: "the album's last track", track: tracks[10].Ref, cursor: 10},
		{name: "a track the album lacks", track: "elsewhere/01", cursor: 0},
		{name: "no track", track: "", cursor: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, lineup := newDetail(t, viewmocks.NewMockPlayer(t))
			album := library.DetailAlbum()

			s.Resize(20) // The panel fits six track rows below the header and the cover.
			listFrom(s, &detailBrowser{err: nil, tracks: tracks, asked: nil})
			lineup.gen = 2

			require.True(t, s.Update(s.Open(&album, tt.track)()))
			assert.Equal(t, tt.cursor, s.list.Pos.Cursor)
			assert.LessOrEqual(t, s.list.Pos.Offset, s.list.Pos.Cursor)
			assert.Greater(t, s.list.Pos.Offset+s.list.Rows, s.list.Pos.Cursor, "the cursor shows")

			lineup.gen = 3

			require.True(t, s.Update(s.Load()()))
			assert.Equal(t, 0, s.list.Pos.Cursor, "a reload starts from the first track")
		})
	}
}

// TestDetailUpdateLandsFailure covers a failed load, which keeps the detail out of its loaded state
// with the error and reports it. A new load clears both for the next answer.
func TestDetailUpdateLandsFailure(t *testing.T) {
	t.Parallel()

	s, lineup := newDetail(t, viewmocks.NewMockPlayer(t))
	lineup.gen = 2

	listFrom(s, &detailBrowser{err: errDetailGone, tracks: nil, asked: nil})

	require.True(t, s.Update(s.Load()()))

	require.ErrorIs(t, s.list.Err, errDetailGone)
	assert.False(t, s.list.Loaded)
	require.Len(t, lineup.reports, 1)
	require.ErrorIs(t, lineup.reports[0].err, errDetailGone)

	lineup.gen = 3
	s.Load()

	require.NoError(t, s.list.Err)
	assert.False(t, s.list.Loaded)
	assert.Equal(t, uint64(3), s.list.Gen)
}

// TestDetailUpdateOthers covers the messages the detail leaves, and the tracks of a detail that has
// closed, which it takes and drops.
func TestDetailUpdateOthers(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, viewmocks.NewMockPlayer(t))

	assert.False(t, s.Update(tea.KeyPressMsg{Code: tea.KeyEnter}), "a key is no message of the detail's")

	s.Close()

	assert.True(t, s.Update(tracksMsg{err: nil, key: source.LocalKey, ref: "mezzanine", tracks: nil, gen: 1}),
		"the tracks of a closed detail are still the detail's")
}

// TestDetailActionsWaitForTracks covers playing and adding doing nothing while the tracks load, so
// no controller call is made with an empty album.
func TestDetailActionsWaitForTracks(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, viewmocks.NewMockPlayer(t))

	assert.Nil(t, s.play())
	assert.Nil(t, s.EnqueueTrack(view.AddToQueue))
	assert.Nil(t, s.EnqueueTrack(view.PlayNext))
	assert.Nil(t, s.addAlbum())
}

// TestDetailPlayFailureReports covers a refused play coming back through the caller's call with the
// controller's error.
func TestDetailPlayFailureReports(t *testing.T) {
	t.Parallel()

	ctrl := viewmocks.NewMockPlayer(t)
	ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(errDetailGone).Once()

	msg, ok := loadedDetail(t, ctrl, 15).play()().(failedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errDetailGone)
}

// TestDetailAddFailureReports covers a refused add coming back through the caller's call.
func TestDetailAddFailureReports(t *testing.T) {
	t.Parallel()

	ctrl := viewmocks.NewMockPlayer(t)
	ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(errDetailGone).Once()

	msg, ok := loadedDetail(t, ctrl, 15).addAlbum()().(failedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errDetailGone)
}

// TestDetailPlayNext covers Play next, which has the track under the cursor play right after what
// plays.
func TestDetailPlayNext(t *testing.T) {
	t.Parallel()

	items := queue.Of(library.DetailTracks())
	ctrl := viewmocks.NewMockPlayer(t)
	ctrl.EXPECT().PlayNext(mock.Anything, items[6:7]).Return(nil).Once()

	s := loadedDetail(t, ctrl, 15)
	s.list.Pos.Cursor = 6

	cmd := s.EnqueueTrack(view.PlayNext)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())
}
