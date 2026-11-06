// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/ui/tui/view/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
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

// listFrom makes browser the active source's browser, which the album detail asks for tracks.
func listFrom(s *State, browser source.Browser) {
	lineupOf(s).list[0].Browser = browser
}

// newDetail returns the Albums view of the local files with the album detail of the board's
// album open in generation 1 and no tracks loaded. It drives ctrl.
func newDetail(t *testing.T, ctrl view.Player) (*State, *fakeLineup) {
	t.Helper()

	s, lineup := newState(t, &designtest.AlbumsBrowser{}, nil)
	album := designtest.DetailAlbum()

	listFrom(s, &detailBrowser{err: nil, tracks: designtest.DetailTracks(), asked: nil})
	s.rt.Player = ctrl
	s.OpenDetail(&album)

	return s, lineup
}

// loadedDetail returns the Albums view with the album detail of the board's album open, its
// tracks landed in generation 1, the cursor on the first track, and room for rows tracks.
func loadedDetail(t *testing.T, ctrl view.Player, rows int) *State {
	t.Helper()

	s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)
	album := designtest.DetailAlbum()

	listFrom(s, &detailBrowser{err: nil, tracks: designtest.DetailTracks(), asked: nil})
	s.rt.Player = ctrl

	_, ok := s.Update(s.OpenDetail(&album)())
	require.True(t, ok)
	require.True(t, s.detail.list.Loaded)

	s.detail.list.Rows = rows

	return s
}

// TestDetailNew covers a new detail showing its album with no tracks, the cursor on the first track.
func TestDetailNew(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, viewmocks.NewMockPlayer(t))

	assert.Equal(t, designtest.DetailAlbum(), s.detail.album)
	assert.Empty(t, s.DetailTracks())
	assert.False(t, s.detail.list.Loaded)
	assert.Equal(t, paging.Position{Cursor: 0, Offset: 0}, s.detail.list.Pos)

	_, ok := s.Focused()
	assert.False(t, ok, "no track has loaded")
}

// TestDetailLoad covers the request asking the album's source for its own Ref under the lineup's
// generation, and dropping the tracks loaded so far until the answer lands.
func TestDetailLoad(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)
	s.detail.list.Pos.Cursor = 4

	lineup := lineupOf(s)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	lineup.ctx, lineup.gen = ctx, 2 //nolint:fatcontext // The next generation runs under a context the test ended.
	browser := &detailBrowser{err: nil, tracks: designtest.DetailTracks(), asked: nil}

	listFrom(s, browser)

	cmd := s.loadDetail()

	assert.False(t, s.detail.list.Loaded, "the tracks loaded so far are dropped")
	assert.Empty(t, s.detail.list.Tracks)
	assert.Equal(t, 0, s.detail.list.Pos.Cursor)
	assert.Equal(t, uint64(2), s.detail.list.Gen)

	msg, ok := cmd().(detailTracksMsg)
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
	s.detail.list.Pos.Cursor = designtest.DetailCursor

	row, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, "Man Next Door", row.Track.Title)
	assert.Equal(t, designtest.DetailCursor, s.detail.list.Pos.Cursor)
	assert.Len(t, s.DetailTracks(), len(designtest.DetailTracks()))
}

// TestMarked covers the keys the view asks the favorites about: its albums, then while the album
// detail shows, the detail's album and its tracks.
func TestMarked(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)
	album := designtest.DetailAlbum()
	tracks := designtest.DetailTracks()
	listed := len(slices.Collect(s.Albums()))

	keys := s.Marked(nil)
	require.Len(t, keys, listed+1+len(tracks))
	assert.Equal(t, favorites.AlbumKey(&album), keys[listed])
	assert.Equal(t, favorites.TrackKey(tracks[0].Source, tracks[0].Ref), keys[listed+1])

	s.CloseDetail()
	assert.Len(t, s.Marked(nil), listed, "a closed detail asks about the albums alone")
}

// TestPlace covers the view's art and breadcrumb: the detail's cover and the album after the title
// while the detail shows, the cards' covers while the grid shows, none while the list shows, and an
// artist's name while the view lists one artist's albums.
func TestPlace(t *testing.T) {
	t.Parallel()

	area := panel(fullWidth, 29)
	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)
	album := designtest.DetailAlbum()

	assert.Equal(t, []artwork.Want{detail.Art(&album)}, s.Art(area))
	assert.Equal(t, []string{Title, album.Title}, s.Crumbs())

	s.CloseDetail()
	assert.Nil(t, s.Art(area), "the list shows no cover")
	assert.Equal(t, []string{Title}, s.Crumbs())

	s.Filter(Artist{Ref: "ar-1", Name: "Massive Attack"})
	assert.Equal(t, []string{Title, "Massive Attack"}, s.Crumbs())

	grid, _ := boardState(t)
	_, ok := grid.Key(keymap.ViewToggle, "")
	require.True(t, ok)
	assert.Len(t, grid.Art(area), len(grid.Shown(area.Width, area.Height)), "one cover per card")
}

// TestDetailResize covers resize fitting the track rows to the panel height and scrolling the cursor
// back into view. Once a taller panel fits every track, it shows them all.
func TestDetailResize(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)
	s.detail.list.Pos.Cursor = 10

	s.Resize(panel(fullWidth, 17))

	assert.Equal(t, 3, s.detail.list.Rows)
	assert.Equal(t, paging.Position{Cursor: 10, Offset: 8}, s.detail.list.Pos)

	s.Resize(panel(fullWidth, 29))

	assert.Equal(t, 15, s.detail.list.Rows)
	assert.Equal(t, paging.Position{Cursor: 10, Offset: 0}, s.detail.list.Pos, "a panel that fits every track shows them all")
}

// TestDetailUpdateLandsTheOpenAlbum covers only the answer for the open album in the latest generation
// landing, and its outcome setting the source's status.
func TestDetailUpdateLandsTheOpenAlbum(t *testing.T) {
	t.Parallel()

	s, lineup := newDetail(t, viewmocks.NewMockPlayer(t))
	lineup.gen = 2

	listFrom(s, &detailBrowser{err: nil, tracks: nil, asked: nil})
	s.loadDetail()

	// tests lists answers that land or are dropped.
	tests := []struct {
		name string
		msg  detailTracksMsg
		want bool
	}{
		{"older generation", detailTracksMsg{err: nil, key: source.LocalKey, ref: "mezzanine", tracks: nil, gen: 1}, false},
		{"other album", detailTracksMsg{err: nil, key: source.LocalKey, ref: "dummy", tracks: nil, gen: 2}, false},
		{"other source", detailTracksMsg{err: nil, key: "subsonic:3", ref: "mezzanine", tracks: nil, gen: 2}, false},
		{"open album", detailTracksMsg{
			err: nil, key: source.LocalKey, ref: "mezzanine", tracks: designtest.DetailTracks(), gen: 2,
		}, true},
	}

	for _, tt := range tests {
		cmd, ok := s.Update(tt.msg)

		assert.True(t, ok, tt.name)
		assert.Nil(t, cmd, tt.name)
		assert.Equal(t, tt.want, len(lineup.reports) == 1, tt.name)
	}

	assert.True(t, s.detail.list.Loaded)
	assert.Len(t, s.detail.list.Tracks, 11)
	assert.Equal(t, []report{{err: nil, key: source.LocalKey, gen: 2}}, lineup.reports)
}

// TestDetailUpdateLandsFailure covers a failed load, which keeps the detail out of its loaded state with
// the error and reports it. A new load clears both for the next answer.
func TestDetailUpdateLandsFailure(t *testing.T) {
	t.Parallel()

	s, lineup := newDetail(t, viewmocks.NewMockPlayer(t))
	lineup.gen = 2

	listFrom(s, &detailBrowser{err: errDetailGone, tracks: nil, asked: nil})

	_, ok := s.Update(s.loadDetail()())
	require.True(t, ok)

	require.ErrorIs(t, s.detail.list.Err, errDetailGone)
	assert.False(t, s.detail.list.Loaded)
	require.Len(t, lineup.reports, 1)
	require.ErrorIs(t, lineup.reports[0].err, errDetailGone)

	lineup.gen = 3
	s.loadDetail()

	require.NoError(t, s.detail.list.Err)
	assert.False(t, s.detail.list.Loaded)
	assert.Equal(t, uint64(3), s.detail.list.Gen)
}

// TestDetailUpdateOthers covers the messages the detail leaves, and the tracks of a detail that has
// closed, which it takes and drops.
func TestDetailUpdateOthers(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, viewmocks.NewMockPlayer(t))

	_, ok := s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.False(t, ok, "a key is no message of the detail's")

	s.CloseDetail()

	cmd, ok := s.Update(detailTracksMsg{err: nil, key: source.LocalKey, ref: "mezzanine", tracks: nil, gen: 1})
	assert.True(t, ok, "the tracks of a closed detail are still the view's")
	assert.Nil(t, cmd)
}

// TestDetailActionsWaitForTracks covers playing and adding doing nothing while the tracks load, so no
// controller call is made with an empty album.
func TestDetailActionsWaitForTracks(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, viewmocks.NewMockPlayer(t))

	assert.Nil(t, s.detailPlay())
	assert.Nil(t, s.detailAddTrack())
	assert.Nil(t, s.detailAddAlbum())
}

// TestDetailPlayFailureReports covers a refused play coming back through the caller's call with the
// controller's error.
func TestDetailPlayFailureReports(t *testing.T) {
	t.Parallel()

	ctrl := viewmocks.NewMockPlayer(t)
	ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(errDetailGone).Once()

	msg, ok := loadedDetail(t, ctrl, 15).detailPlay()().(failedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errDetailGone)
}

// TestDetailAddFailureReports covers a refused add coming back through the caller's call.
func TestDetailAddFailureReports(t *testing.T) {
	t.Parallel()

	ctrl := viewmocks.NewMockPlayer(t)
	ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(errDetailGone).Once()

	msg, ok := loadedDetail(t, ctrl, 15).detailAddAlbum()().(failedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errDetailGone)
}
