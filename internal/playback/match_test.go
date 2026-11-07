// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestIsTrack covers an item being a track: the same ref from the same source. It is never the
// track of another source. The zero item is never a track.
func TestIsTrack(t *testing.T) {
	t.Parallel()

	item := Item{Source: "local", Ref: "/m/a.flac"}

	assert.True(t, item.IsTrack(&catalog.Track{Source: "local", Ref: "/m/a.flac"}))
	assert.False(t, item.IsTrack(&catalog.Track{Source: "subsonic:3", Ref: "/m/a.flac"}), "another source's")
	assert.False(t, item.IsTrack(&catalog.Track{Source: "local", Ref: "/m/b.flac"}))

	var none Item

	assert.False(t, none.IsTrack(&catalog.Track{}), "the zero item is no track")
}

// TestIsOfAlbum covers an item coming from an album by its source, title and artist.
func TestIsOfAlbum(t *testing.T) {
	t.Parallel()

	item := Item{Source: "local", Album: "Mezzanine", Artist: "Massive Attack"}

	assert.True(t, item.IsOfAlbum(&catalog.Album{Source: "local", Title: "Mezzanine", Artist: "Massive Attack"}))
	assert.False(t, item.IsOfAlbum(&catalog.Album{Source: "plex:1", Title: "Mezzanine", Artist: "Massive Attack"}))
	assert.False(t, item.IsOfAlbum(&catalog.Album{Source: "local", Title: "Protection", Artist: "Massive Attack"}))
	assert.False(t, item.IsOfAlbum(&catalog.Album{Source: "local", Title: "Mezzanine", Artist: "Tricky"}))
}

// TestIsFrom covers an item queued from a list, and one queued from none, which is from no list.
func TestIsFrom(t *testing.T) {
	t.Parallel()

	mix := catalog.Origin{Source: "playlists", Ref: "7"}
	item := Item{From: mix}

	assert.True(t, item.IsFrom(mix))
	assert.False(t, item.IsFrom(catalog.Origin{Source: "playlists", Ref: "8"}))

	var none Item

	assert.False(t, none.IsFrom(catalog.Origin{Source: "", Ref: ""}), "an item from no list is from none")
}

// TestQueueFrom covers the queue that plays a list from a row:
//   - the rows that cannot play are left out.
//   - the row played from lands where it sits among the rest.
//   - the first playable row after it stands in for one that cannot play.
//   - a row past every playable one starts past the end.
func TestQueueFrom(t *testing.T) {
	t.Parallel()

	refs := []string{"a", "b", "c", "d"}
	gone := map[int]bool{1: true, 3: true}
	item := func(at int) (Item, bool) {
		return Item{Source: "local", Ref: refs[at]}, !gone[at]
	}

	tests := []struct {
		// name names the case.
		name string
		// want are the refs of the items.
		want []string
		// from is the row played from.
		from int
		// start is where it lands.
		start int
	}{
		{name: "playable row", want: []string{"a", "c"}, from: 2, start: 1},
		{name: "row that cannot play", want: []string{"a", "c"}, from: 1, start: 1},
		{name: "no playable row after", want: []string{"a", "c"}, from: 3, start: 2},
		{name: "first row", want: []string{"a", "c"}, from: 0, start: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			items, start := QueueFrom(len(refs), item, tt.from)

			got := make([]string, 0, len(items))
			for i := range items {
				got = append(got, items[i].Ref)
			}

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.start, start)
		})
	}

	items, start := QueueFrom(0, item, 0)
	assert.Empty(t, items)
	assert.Zero(t, start)
}
