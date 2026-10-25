// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"
	"fmt"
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

// detailTracks returns the eleven tracks of Mezzanine the album detail board lists, from the
// local files as 16-bit FLAC at 44.1 kHz.
func detailTracks() []media.Track {
	// rows lists the board's track titles and lengths, in album order.
	rows := []struct {
		title  string
		length time.Duration
	}{
		{"Angel", minSec(6, 18)},
		{"Risingson", minSec(4, 58)},
		{"Teardrop", minSec(5, 29)},
		{"Inertia Creeps", minSec(5, 56)},
		{"Exchange", minSec(4, 11)},
		{"Dissolved Girl", minSec(6, 5)},
		{"Man Next Door", minSec(5, 55)},
		{"Black Milk", minSec(6, 20)},
		{"Mezzanine", minSec(5, 54)},
		{"Group Four", minSec(8, 13)},
		{"(Exchange)", minSec(4, 12)},
	}

	tracks := make([]media.Track, 0, len(rows))
	for i, row := range rows {
		tracks = append(tracks, media.Track{
			Source: LocalKey, Ref: fmt.Sprintf("mezzanine/%02d", i+1), Title: row.title, Artist: "Massive Attack",
			Album: "Mezzanine", Genre: "Trip hop", Format: media.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100},
			Year: 1998, Disc: 1, Number: i + 1, Duration: row.length,
		})
	}

	return tracks
}

// TestQueueItems covers the queue items of the album detail board's tracks: the tracks' order,
// sources, refs and metadata kept, each track's number, and the album's count of 11 on every
// item, with no disc on an album of one disc.
func TestQueueItems(t *testing.T) {
	t.Parallel()

	tracks := detailTracks()
	items := QueueItems(tracks)

	require.Len(t, items, len(tracks))

	for i := range tracks {
		want := playback.ItemOf(tracks[i])
		want.TrackCount = len(tracks)

		assert.Equal(t, want, items[i])
	}

	assert.Equal(t, playback.Item{
		Source: LocalKey, Ref: "mezzanine/06", Title: "Dissolved Girl", Artist: "Massive Attack",
		Album: "Mezzanine", Format: media.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100}, Year: 1998,
		Number: 6, TrackCount: 11, Duration: minSec(6, 5),
	}, items[5])
}

// TestQueueItemsPlaces covers where the items of other albums sit: each disc of an album of
// several discs counts its own tracks and keeps its number, disc 1 and a track without a disc
// among them, as the album detail numbers them 1-2 and 2-1. A disc whose listing leaves out a
// track counts up to its highest number, a track with no number keeps the count without a
// number, and an album without discs or numbers counts its tracks.
func TestQueueItemsPlaces(t *testing.T) {
	t.Parallel()

	// place is where an item sits: its disc, number and count.
	type place struct {
		disc, number, count int
	}

	// tests lists each album's tracks, as disc and number pairs, and the places of their items.
	tests := []struct {
		name   string
		tracks [][2]int
		want   []place
	}{
		{
			name:   "two discs",
			tracks: [][2]int{{1, 1}, {1, 2}, {2, 1}, {2, 2}, {2, 3}},
			want:   []place{{1, 1, 2}, {1, 2, 2}, {2, 1, 3}, {2, 2, 3}, {2, 3, 3}},
		},
		{
			name:   "a first disc without its number",
			tracks: [][2]int{{0, 1}, {0, 2}, {2, 1}},
			want:   []place{{1, 1, 2}, {1, 2, 2}, {2, 1, 1}},
		},
		{
			name:   "a track left out",
			tracks: [][2]int{{1, 1}, {1, 2}, {1, 4}},
			want:   []place{{0, 1, 4}, {0, 2, 4}, {0, 4, 4}},
		},
		{
			name:   "a track without a number",
			tracks: [][2]int{{0, 1}, {0, 0}, {0, 3}},
			want:   []place{{0, 1, 3}, {0, 0, 3}, {0, 3, 3}},
		},
		{
			name:   "no discs or numbers",
			tracks: [][2]int{{0, 0}, {0, 0}},
			want:   []place{{0, 0, 2}, {0, 0, 2}},
		},
		{name: "no tracks", tracks: nil, want: []place{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tracks := make([]media.Track, 0, len(tt.tracks))
			for _, track := range tt.tracks {
				tracks = append(tracks, media.Track{Source: LocalKey, Ref: "r", Disc: track[0], Number: track[1]})
			}

			got := make([]place, 0, len(tracks))
			for _, item := range QueueItems(tracks) {
				got = append(got, place{disc: item.Disc, number: item.Number, count: item.TrackCount})
			}

			assert.Equal(t, tt.want, got)
		})
	}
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
	assert.Equal(t, QueueItems(browser.tracks), items)
	assert.Equal(t, 2, items[1].TrackCount, "each item knows how many tracks the album holds")
	assert.Equal(t, []string{"al-1"}, browser.refs)

	browser.err = errAlbumRefused

	_, err = AlbumItems(t.Context(), browser, "al-1")
	require.ErrorIs(t, err, errAlbumRefused)
}
