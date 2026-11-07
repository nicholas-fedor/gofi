// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// The counts the boards' sidebars show beside the album counts of the source menu boards.
const (
	// boardServerArtists is how many artists Navidrome lists, once its Artists view was browsed.
	boardServerArtists = 694
	// boardLocalTracks is how many tracks the local files list.
	boardLocalTracks = 8412
	// boardServerTracks is how many tracks Navidrome lists, once its Tracks view was browsed.
	boardServerTracks = 23565
)

// withCounts returns a copy of a sidebar's sources each showing the count counts holds for it by
// its key. A source shows no count when counts holds none for it. The sidebar shows the counts of
// the kind the open view counts.
//
// Parameters:
//   - entries: the sources.
//   - counts: the counts to show, by source key.
//
// Returns:
//   - []panel.Choice: the sources with their counts.
func withCounts(entries []panel.Choice, counts map[string]int) []panel.Choice {
	shown := make([]panel.Choice, 0, len(entries))

	for _, entry := range entries {
		entry.Count, entry.Counted = counts[entry.Key]
		shown = append(shown, entry)
	}

	return shown
}

// artistsLineup returns the sidebar of the Artists board, which counts artists: the local files
// from their index, and no count for Navidrome, whose Artists view was not browsed in this run.
//
// Returns:
//   - []panel.Choice: the sources.
func artistsLineup() []panel.Choice {
	return withCounts(designMenu(), map[string]int{source.LocalKey: library.ArtistsCount})
}

// browsedArtistsLineup returns the sidebar of the Artists favorites board, where Navidrome's
// Artists view was browsed too, so it counts Navidrome's artists as well.
//
// Returns:
//   - []panel.Choice: the sources.
func browsedArtistsLineup() []panel.Choice {
	return withCounts(designMenu(), map[string]int{source.LocalKey: library.ArtistsCount, designtest.ServerKey: boardServerArtists})
}

// tracksLineup returns the sidebar of the Tracks boards, which count tracks: the local files and
// Navidrome, whose Tracks view was browsed to its end.
//
// Returns:
//   - []panel.Choice: the sources.
func tracksLineup() []panel.Choice {
	return withCounts(designMenu(), map[string]int{source.LocalKey: boardLocalTracks, designtest.ServerKey: boardServerTracks})
}
