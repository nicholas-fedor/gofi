// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	viewmocks "github.com/nicholas-fedor/gofi/internal/ui/tui/view/mocks"
)

// detailBrowser is a source that lists no albums and lists the board album's tracks, or fails. It
// records the albums whose tracks it was asked for.
type detailBrowser struct {
	// err fails AlbumTracks when set.
	err error
	// tracks are the tracks AlbumTracks returns.
	tracks []media.Track
	// asked records the albums AlbumTracks was asked for, in order.
	asked []string
}

// errDetailGone is the failure the fake browser reports for an album the source cannot list.
var errDetailGone = errors.New("album gone")

// Albums lists nothing, since the tests ask the detail alone.
func (*detailBrowser) Albums(context.Context, media.AlbumQuery) (media.Page[media.Album], error) {
	return media.Page[media.Album]{}, nil
}

// AlbumTracks records the album and returns the tracks, or the failure, or the context's error
// once the context ends.
func (b *detailBrowser) AlbumTracks(ctx context.Context, album string) ([]media.Track, error) {
	b.asked = append(b.asked, album)

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return slices.Clone(b.tracks), b.err
}

// TestDetailNew covers a new detail showing its album with no tracks, the cursor on the first track.
func TestDetailNew(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, viewmocks.NewMockPlayer(t))

	assert.Equal(t, designtest.DetailAlbum(), s.album)
	assert.Empty(t, s.Tracks())
	assert.False(t, s.list.Loaded)
	assert.Equal(t, paging.Position{Cursor: 0, Offset: 0}, s.list.Pos)

	_, ok := s.Focused()
	assert.False(t, ok, "no track has loaded")
}

// TestDetailLoad covers the request asking the album's source for its own Ref under the lineup's
// generation, and dropping the tracks loaded so far until the answer lands.
func TestDetailLoad(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)
	s.list.Pos.Cursor = 4

	lineup := lineupOf(s)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	lineup.ctx, lineup.gen = ctx, 2 //nolint:fatcontext // The next generation runs under a context the test ended.
	browser := &detailBrowser{err: nil, tracks: designtest.DetailTracks(), asked: nil}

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

// TestDetailFocused covers the track under the cursor once the tracks load.
func TestDetailFocused(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)
	s.list.Pos.Cursor = designtest.DetailCursor

	row, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, "Man Next Door", row.Track.Title)
	assert.Equal(t, designtest.DetailCursor, s.list.Pos.Cursor)
	assert.Len(t, s.Tracks(), len(designtest.DetailTracks()))
}

// TestDetailResize covers Resize fitting the track rows to the panel height and scrolling the cursor
// back into view. Once a taller panel fits every track, it shows them all.
func TestDetailResize(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)
	s.list.Pos.Cursor = 10

	s.Resize(17)

	assert.Equal(t, 3, s.list.Rows)
	assert.Equal(t, paging.Position{Cursor: 10, Offset: 8}, s.list.Pos)

	s.Resize(29)

	assert.Equal(t, 15, s.list.Rows)
	assert.Equal(t, paging.Position{Cursor: 10, Offset: 0}, s.list.Pos, "a panel that fits every track shows them all")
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
			err: nil, key: source.LocalKey, ref: "mezzanine", tracks: designtest.DetailTracks(), gen: 2,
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

// TestDetailUpdateLandsFailure covers a failed load, which keeps the detail out of its loaded state with
// the error and reports it. A new load clears both for the next answer.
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

// TestDetailActionsWaitForTracks covers playing and adding doing nothing while the tracks load, so no
// controller call is made with an empty album.
func TestDetailActionsWaitForTracks(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, viewmocks.NewMockPlayer(t))

	assert.Nil(t, s.play())
	assert.Nil(t, s.addTrack())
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
