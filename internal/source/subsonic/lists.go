// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"fmt"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// The getAlbumList2 lists, one for each album order, and the years that bound the byYear list.
const (
	// ListNewest is the list that starts with the most recently added album.
	ListNewest = "newest"
	// ListByName is the list of albums by title.
	ListByName = "alphabeticalByName"
	// ListByArtist is the list of albums by album artist, and each artist's albums by title.
	ListByArtist = "alphabeticalByArtist"
	// ListByYear is the list of the albums released from fromYear to toYear, oldest first when
	// fromYear is the lower. Servers refuse it without both years.
	ListByYear = "byYear"
	// ListFrequent is the list that starts with the most played album. Navidrome leaves out the
	// albums never played.
	ListFrequent = "frequent"
	// ListRandom is a random list, shuffled again on every call.
	ListRandom = "random"
	// firstYear is the fromYear of the byYear list. It is 0 so that albums without a year are
	// listed too, first. Servers give such albums year 0.
	firstYear = "0"
	// lastYear is the toYear of the byYear list, a year after every album's.
	lastYear = "9999"
	// typeParam is the getAlbumList2 parameter that names the list.
	typeParam = "type"
)

// listParams returns the getAlbumList2 parameters that select the list in an order.
//
// Parameters:
//   - sort: the order.
//
// Returns:
//   - [url.Values]: the list type, and the years of the byYear list.
//   - error: [catalog.ErrUnsupportedSort] for a value that names no order.
func listParams(sort catalog.AlbumSort) (url.Values, error) {
	switch sort {
	case catalog.SortAdded:
		return url.Values{typeParam: {ListNewest}}, nil
	case catalog.SortName:
		return url.Values{typeParam: {ListByName}}, nil
	case catalog.SortArtist:
		return url.Values{typeParam: {ListByArtist}}, nil
	case catalog.SortYear:
		return url.Values{typeParam: {ListByYear}, "fromYear": {firstYear}, "toYear": {lastYear}}, nil
	case catalog.SortPlays:
		return url.Values{typeParam: {ListFrequent}}, nil
	case catalog.SortRandom:
		return url.Values{typeParam: {ListRandom}}, nil
	default:
		return nil, fmt.Errorf("getAlbumList2: %w: %s", catalog.ErrUnsupportedSort, sort)
	}
}
