// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Text the players and the Now playing view show while nothing is current.
const (
	// IdleTitle takes the title's place when nothing is current.
	IdleTitle = "Nothing playing"
	// IdleHint takes the album's place when nothing is current.
	IdleHint = "Pick something from your library"
)

// Text of the up next lists.
const (
	// UpNextHeader heads the up next list of the mini player and of the Now playing view.
	UpNextHeader = "UP NEXT"
	// LiveLength takes the place of a live entry's length in the lists that show lengths.
	LiveLength = "live"
)

// TrackLines returns the three rows of a track's info block with their styles.
//
// Parameters:
//   - item: the track.
//   - pal: the styles to draw with.
//
// Returns:
//   - [layout.BlockRows]style.Segment: the bold title, the muted artist, and the dim album and
//     year.
func TrackLines(item *queue.Item, pal *style.Palette) [layout.BlockRows]style.Segment {
	var parts []string

	if item.Album != "" {
		parts = append(parts, item.Album)
	}

	if item.Year > 0 {
		parts = append(parts, strconv.Itoa(item.Year))
	}

	return [layout.BlockRows]style.Segment{
		{Style: pal.Title, Text: item.Title},
		{Style: pal.Muted, Text: item.Artist},
		{Style: pal.Dim, Text: strings.Join(parts, style.Separator)},
	}
}

// EntryLength formats an entry's length for the up next lists. A live entry reads live, and any
// other shows its length, or 0:00 when it is unknown.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - string: LiveLength, or the length, such as "6:05".
func EntryLength(item *queue.Item) string {
	if stations.IsStation(item) {
		return LiveLength
	}

	return format.Clock(item.Duration)
}
