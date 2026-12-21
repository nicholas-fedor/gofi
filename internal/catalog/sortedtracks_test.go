// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestSortedTracks covers each track order either way over a listing read whole:
//   - by artist, with names compared by their keys and each album's tracks by disc and number
//     either way.
//   - by title, with a sort title counting over the name.
//   - by album, by when each was added, and by length.
//   - a track missing what the order sorts by last, whichever way it runs.
//   - a page cut from the sorted listing, with the listing's count.
func TestSortedTracks(t *testing.T) {
	t.Parallel()

	day := time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	track := func(ref, title, artist, album string, disc, number int, length time.Duration, days int) DatedTrack {
		added := time.Time{}
		if days > 0 {
			added = day.AddDate(0, 0, days)
		}

		return DatedTrack{Added: added, SortTitle: "", Track: Track{
			Ref: ref, Title: title, Artist: artist, Album: album, Disc: disc, Number: number, Duration: length,
		}}
	}

	tracks := []DatedTrack{
		track("t1", "Teardrop", "Massive Attack", "Mezzanine", 1, 3, 5*time.Minute, 3),
		track("t2", "Angel", "Massive Attack", "Mezzanine", 1, 1, 6*time.Minute, 1),
		track("t3", "Help!", "The Beatles", "Help!", 1, 1, 2*time.Minute, 2),
		track("t4", "Untitled", "", "", 0, 0, 0, 0),
	}
	tracks[2].SortTitle = "Zzz"

	for _, tt := range []struct {
		// name names the case.
		name string
		// query is the page.
		query TrackQuery
		// want lists the refs of the page.
		want []string
	}{
		{name: "artist", query: TrackQuery{Limit: 10, Sort: TrackArtist}, want: []string{"t3", "t2", "t1", "t4"}},
		{
			name: "artist reversed", query: TrackQuery{Limit: 10, Sort: TrackArtist, Reversed: true},
			want: []string{"t2", "t1", "t3", "t4"},
		},
		{name: "title", query: TrackQuery{Limit: 10, Sort: TrackTitle}, want: []string{"t2", "t1", "t4", "t3"}},
		{name: "album", query: TrackQuery{Limit: 10, Sort: TrackAlbum}, want: []string{"t3", "t2", "t1", "t4"}},
		{name: "added", query: TrackQuery{Limit: 10, Sort: TrackAdded}, want: []string{"t1", "t3", "t2", "t4"}},
		{
			name: "added reversed", query: TrackQuery{Limit: 10, Sort: TrackAdded, Reversed: true},
			want: []string{"t2", "t3", "t1", "t4"},
		},
		{name: "length", query: TrackQuery{Limit: 10, Sort: TrackLength}, want: []string{"t3", "t1", "t2", "t4"}},
		{name: "page", query: TrackQuery{Offset: 1, Limit: 2, Sort: TrackTitle}, want: []string{"t1", "t4"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page := SortedTracks(tracks, tt.query, DefaultArticles())

			refs := make([]string, 0, len(page.Items))
			for _, item := range page.Items {
				refs = append(refs, item.Ref)
			}

			assert.Equal(t, tt.want, refs)
			assert.Equal(t, len(tracks), page.Total)
		})
	}
}
