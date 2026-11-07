// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import "errors"

// ListQuery selects one page of a listing, such as a source's artists.
type ListQuery struct {
	// Offset is how many entries of the listing come before the page.
	Offset int
	// Limit is the most entries the page holds.
	Limit int
}

// AlbumQuery selects one page of a source's albums.
type AlbumQuery struct {
	// Artist is the Ref of the artist whose albums to list, or "" for every album.
	Artist string
	// Offset is how many albums of the listing come before the page.
	Offset int
	// Limit is the most albums the page holds.
	Limit int
	// Sort is the order of the listing. The zero value, [SortAdded], lists the most recently
	// added albums first.
	Sort AlbumSort
}

// Page is one page of a listing, such as a page of a source's albums.
type Page[T any] struct {
	// Items are the page's entries in listing order. A page holds fewer than its query asked for
	// only at the end of the listing.
	Items []T
	// Total is how many entries the whole listing holds, or [TotalUnknown] when the source does
	// not say.
	Total int
}

// TotalUnknown is the [Page.Total] of a listing whose source does not report its size.
const TotalUnknown = -1

// The failures of a query a listing refuses.
var (
	// ErrBadListQuery is returned by a listing for a negative offset or a limit below 1. A
	// source's artists are one such listing.
	ErrBadListQuery = errors.New("invalid list query")
	// ErrBadAlbumQuery is returned by an album listing for a negative offset or a limit below 1.
	ErrBadAlbumQuery = errors.New("invalid album query")
)
