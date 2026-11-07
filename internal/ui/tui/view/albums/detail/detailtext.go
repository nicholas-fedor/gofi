// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// detailFooter returns the bottom border text of the album detail: the track count and the album
// length, such as "11 tracks · 63:23".
//
// Parameters:
//   - album: the album.
//   - list: its tracks.
//
// Returns:
//   - string: the known parts, or "" when neither is known.
func detailFooter(album *media.Album, list *detail.List) string {
	count, length := detail.Totals(album, list)

	total := ""
	if length > 0 {
		total = format.AlbumLength(length)
	}

	return format.Join(trackCount(count), total)
}

// detailMeta returns the meta row of the album detail: the year, the genre, the track count and the
// length in minutes, each left out when unknown.
//
// Parameters:
//   - album: the album.
//   - list: its tracks.
//
// Returns:
//   - string: the known parts, joined by MetaSeparator.
func detailMeta(album *media.Album, list *detail.List) string {
	count, length := detail.Totals(album, list)
	parts := []string{format.Year(album.Year), album.Genre, trackCount(count), minutes(length)}

	return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), detail.MetaSeparator)
}

// minutes formats an album's length in whole minutes, such as "63 min". A length under a minute
// counts as one.
//
// Parameters:
//   - length: the length, or 0 when unknown.
//
// Returns:
//   - string: the minutes, or "" when the length is unknown.
func minutes(length time.Duration) string {
	if length <= 0 {
		return ""
	}

	return strconv.Itoa(max(int(length.Round(time.Minute)/time.Minute), 1)) + " min"
}

// trackCount formats a track count, such as "1 track" or "11 tracks".
//
// Parameters:
//   - count: the number of tracks, or -1 when unknown.
//
// Returns:
//   - string: the count with its noun, or "" when the count is unknown.
func trackCount(count int) string {
	if count < 0 {
		return ""
	}

	return format.Plural(count, "track")
}
