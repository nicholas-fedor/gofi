// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// detailBrowser is a source that lists no albums and lists the board album's tracks, or fails. It
// records the albums whose tracks it was asked for.
type detailBrowser struct {
	// err fails AlbumTracks when set.
	err error
	// tracks are the tracks AlbumTracks returns.
	tracks []catalog.Track
	// asked records the albums AlbumTracks was asked for, in order.
	asked []string
}

// errDetailGone is the failure the fake browser reports for an album the source cannot list.
var errDetailGone = errors.New("album gone")

// Albums lists nothing, since the tests exercise the detail alone.
//
// Returns:
//   - catalog.Page[catalog.Album]: always an empty page.
//   - error: always nil.
func (*detailBrowser) Albums(context.Context, catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return catalog.Page[catalog.Album]{}, nil
}

// AlbumTracks records the album and returns the tracks, or the failure, or the context's error once
// the context ends.
//
// Parameters:
//   - ctx: bounds the call.
//   - album: the album's Ref.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the failure, or ctx's end.
func (b *detailBrowser) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	b.asked = append(b.asked, album)

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return slices.Clone(b.tracks), b.err
}

// TestDetailNew covers a new detail showing its album with no tracks, and the cursor on the first
// track.
func TestDetailNew(t *testing.T) {
	t.Parallel()

	s, _ := newDetail(t, viewmocks.NewMockPlayer(t))

	assert.Equal(t, library.DetailAlbum(), s.album)
	assert.Empty(t, s.list.Tracks)
	assert.False(t, s.list.Loaded)
	assert.Equal(t, paging.Position{Cursor: 0, Offset: 0, Free: false}, s.list.Pos)

	_, ok := s.Focused()
	assert.False(t, ok, "no track has loaded")
}

// TestDetailFocused covers the track under the cursor once the tracks load.
func TestDetailFocused(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)
	s.list.Pos.Cursor = library.DetailCursor

	row, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, "Man Next Door", row.Track.Title)
	assert.Equal(t, library.DetailCursor, s.list.Pos.Cursor)
	assert.Len(t, s.list.Tracks, len(library.DetailTracks()))
}

// TestDetailResize covers Resize fitting the track rows to the panel height and scrolling the cursor
// back into view. Once a taller panel fits every track, it shows them all.
func TestDetailResize(t *testing.T) {
	t.Parallel()

	s := loadedDetail(t, viewmocks.NewMockPlayer(t), 15)
	s.list.Pos.Cursor = 10

	s.Resize(17)

	assert.Equal(t, 3, s.list.Rows)
	assert.Equal(t, paging.Position{Cursor: 10, Offset: 8, Free: false}, s.list.Pos)

	s.Resize(29)

	assert.Equal(t, 15, s.list.Rows)
	assert.Equal(t, paging.Position{Cursor: 10, Offset: 0, Free: false}, s.list.Pos, "a panel that fits every track shows them all")
}
