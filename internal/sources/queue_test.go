// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// albumBrowser lists one album's tracks from memory, records the albums it is asked for, and
// fails with err when it is set.
type albumBrowser struct {
	// err fails every call when set.
	err error
	// tracks are the album's tracks.
	tracks []media.Track
	// refs records the albums AlbumTracks was asked for, in order.
	refs []string
}

// albumBrowser stands in for a source's browser.
var _ Browser = (*albumBrowser)(nil)

// errAlbumRefused is the failure the album browser reports when a test sets it.
var errAlbumRefused = errors.New("refused")

// Albums lists no albums.
//
// Parameters:
//   - ctx: unused.
//   - q: unused.
//
// Returns:
//   - Page[Album]: an empty page.
//   - error: err.
func (b *albumBrowser) Albums(context.Context, media.AlbumQuery) (media.Page[media.Album], error) {
	return media.Page[media.Album]{Items: nil, Total: 0}, b.err
}

// AlbumTracks records album and returns the tracks.
//
// Parameters:
//   - ctx: unused.
//   - album: the album's Ref, which is recorded.
//
// Returns:
//   - []Track: the tracks.
//   - error: err.
func (b *albumBrowser) AlbumTracks(_ context.Context, album string) ([]media.Track, error) {
	b.refs = append(b.refs, album)

	if b.err != nil {
		return nil, b.err
	}

	return b.tracks, nil
}

// minSec builds a length from minutes and seconds.
func minSec(minutes, seconds int) time.Duration {
	return time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second
}

// TestAlbumItems covers an album's tracks becoming queue items in order, carrying their
// source and ref, and a failure to list them being wrapped.
func TestAlbumItems(t *testing.T) {
	t.Parallel()

	browser := &albumBrowser{err: nil, refs: nil, tracks: []media.Track{
		{
			Source: "navidrome:3", Ref: "t1", Title: "Angel", Artist: "Massive Attack", Album: "Mezzanine", Year: 1998,
			Duration: minSec(6, 19),
		},
		{
			Source: "navidrome:3", Ref: "t2", Title: "Risingson", Artist: "Massive Attack", Album: "Mezzanine",
			Year: 1998, Duration: minSec(4, 58),
		},
	}}

	items, err := AlbumItems(t.Context(), browser, "al-1")
	require.NoError(t, err)
	assert.Equal(t, playback.QueueOf(browser.tracks), items)
	assert.Equal(t, 2, items[1].TrackCount, "each item knows how many tracks the album holds")
	assert.Equal(t, []string{"al-1"}, browser.refs)

	browser.err = errAlbumRefused

	_, err = AlbumItems(t.Context(), browser, "al-1")
	require.ErrorIs(t, err, errAlbumRefused)
}
