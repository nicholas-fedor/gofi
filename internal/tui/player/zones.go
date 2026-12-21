// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// NowViewZone is the cover art and the track's info block, which open the Now playing view.
type NowViewZone struct{}

// ArtistZone is the artist row of a player's info block, which opens the artist's albums on its
// source.
type ArtistZone struct {
	// Source is the key of the artist's source.
	Source string
	// Ref is the artist's ref in its source.
	Ref string
	// Name is the artist's name.
	Name string
}

// AlbumZone is the album row of a player's info block, which opens the album's detail on its
// source.
type AlbumZone struct {
	// Source is the key of the album's source.
	Source string
	// Ref is the album's ref in its source.
	Ref string
	// Title is the album's title.
	Title string
	// Artist is the album's artist.
	Artist string
	// ArtistRef is the album artist's ref in its source, or "".
	ArtistRef string
	// Track is the ref of the track that plays, which the detail puts its cursor on.
	Track string
}

// QueueViewZone is the next track at the right of a player and the Next label above it, which open
// the Queue view.
type QueueViewZone struct{}

// Album returns the album the zone opens.
//
// Returns:
//   - catalog.Album: the album, with what the zone knows of it.
func (z AlbumZone) Album() catalog.Album {
	return catalog.Album{
		Added: time.Time{}, Source: z.Source, Ref: z.Ref, Title: z.Title, SortTitle: "", Artist: z.Artist,
		ArtistRef: z.ArtistRef,
		Genre:     "", Year: 0, Tracks: 0, Duration: 0,
	}
}

// Artist returns the artist the zone opens.
//
// Returns:
//   - catalog.Artist: the artist, with what the zone knows of it.
func (z ArtistZone) Artist() catalog.Artist {
	return catalog.Artist{Source: z.Source, Ref: z.Ref, Name: z.Name, Albums: 0}
}

// MarkInfoBlock marks the rows of a player's info block, each as far as it may run.
//
// The artist row of a track whose artist ref is known is an [ArtistZone], and the album row of a
// track with an album and its ref is an [AlbumZone]. Every other row opens the Now playing view.
//
// Parameters:
//   - cv: the canvas to mark.
//   - col: the first column of the block.
//   - row: the title row.
//   - tr: the controls beside the block.
//   - st: the playback state the block shows.
func MarkInfoBlock(cv *canvas.Canvas, col, row int, tr transport.Transport, st *playback.State) {
	tags := [layout.BlockRows]any{NowViewZone{}, NowViewZone{}, NowViewZone{}}

	if item, ok := st.NowPlaying(); ok {
		if item.ArtistRef != "" {
			tags[1] = ArtistZone{Source: item.Source, Ref: item.ArtistRef, Name: item.Artist}
		}

		if item.Album != "" && item.AlbumRef != "" {
			tags[2] = AlbumZone{
				Source: item.Source, Ref: item.AlbumRef, Title: item.Album, Artist: item.Artist,
				ArtistRef: item.ArtistRef, Track: item.Ref,
			}
		}
	}

	for i, end := range infoEnds(tr) {
		cv.MarkHover(col, row+i, end-col, 1, tags[i])
	}
}
