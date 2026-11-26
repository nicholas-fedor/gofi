// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
)

// The counts the boards' sidebars show beside the album counts of the source menu boards.
const (
	// boardServerArtists is how many artists Navidrome lists, once its Artists view was browsed.
	boardServerArtists = 694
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
//   - []sourcelist.Choice: the sources with their counts.
func withCounts(entries []sourcelist.Choice, counts map[string]int) []sourcelist.Choice {
	shown := make([]sourcelist.Choice, 0, len(entries))

	for _, entry := range entries {
		entry.Count, entry.Counted = counts[entry.Key]
		shown = append(shown, entry)
	}

	return shown
}
