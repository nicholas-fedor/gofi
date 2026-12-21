// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// TestMarkInfoBlock covers the info block's rows, each as far as it may run beside the controls:
//   - with nothing current, every row opens the Now playing view.
//   - a track with its artist and album refs links its artist row and its album row.
//   - a track without the refs, or without an album, keeps the Now playing view on those rows.
func TestMarkInfoBlock(t *testing.T) {
	t.Parallel()

	tr := transport.Transport{Center: 37, Row: 1, Gap: transport.ModeGap, Edge: 0, Follows: transport.FollowsVolume, Boxed: true}
	linked := queue.Item{
		Source: "subsonic:3", Ref: "s-1", Title: "Angel", Artist: "Massive Attack", ArtistRef: "ar-9",
		Album: "Mezzanine", AlbumRef: "al-7",
	}
	bare := linked
	bare.ArtistRef, bare.Album = "", ""

	// tests lists each state with the tags of the title, artist, and album rows.
	tests := []struct {
		// name names the case.
		name string
		// st is the playback state.
		st playback.State
		// want are the tags, from the title row.
		want [layout.BlockRows]any
	}{
		{name: "idle", st: playback.State{}, want: [layout.BlockRows]any{NowViewZone{}, NowViewZone{}, NowViewZone{}}},
		{
			name: "linked", st: playing(linked),
			want: [layout.BlockRows]any{
				NowViewZone{},
				ArtistZone{Source: "subsonic:3", Ref: "ar-9", Name: "Massive Attack"},
				AlbumZone{
					Source: "subsonic:3", Ref: "al-7", Title: "Mezzanine", Artist: "Massive Attack", ArtistRef: "ar-9",
					Track: "s-1",
				},
			},
		},
		{name: "bare", st: playing(bare), want: [layout.BlockRows]any{NowViewZone{}, NowViewZone{}, NowViewZone{}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(80, 3, canvas.Style{})
			MarkInfoBlock(cv, 3, 0, tr, &tt.st)

			zones := cv.Zones()
			require.Len(t, zones, layout.BlockRows)

			for i, end := range infoEnds(tr) {
				cells := layout.Rect{Col: 3, Row: i, Width: end - 3, Height: 1}
				assert.Equal(t, canvas.Zone{Tag: tt.want[i], Cells: cells, Hover: true}, zones[i])
			}
		})
	}
}

// TestZoneValues covers the album and the artist each link opens.
func TestZoneValues(t *testing.T) {
	t.Parallel()

	assert.Equal(t, catalog.Artist{Source: "plex:2", Ref: "3", Name: "Massive Attack"},
		ArtistZone{Source: "plex:2", Ref: "3", Name: "Massive Attack"}.Artist())
	assert.Equal(t, catalog.Album{Source: "plex:2", Ref: "6", Title: "Mezzanine", Artist: "Massive Attack"},
		AlbumZone{Source: "plex:2", Ref: "6", Title: "Mezzanine", Artist: "Massive Attack"}.Album())
}

// playing returns a playback state playing item, the only entry of its queue.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - playback.State: the state.
func playing(item queue.Item) playback.State {
	return playback.State{
		Queue: []queue.Entry{{ID: 1, Item: item}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	}
}
