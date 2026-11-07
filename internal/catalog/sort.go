// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"errors"
	"fmt"
	"strconv"
)

// AlbumSort is an order of an album listing, which [AlbumQuery.Sort] selects. Each source
// lists the orders it supports, and its album listing refuses the others with
// [ErrUnsupportedSort]. Gofi sorts albums itself for the local catalog and for an artist's album
// listing that a server sends whole. There every tie is broken the same way on every page, so
// pages never repeat or skip an album. Where a server sorts them, ties fall to the server's own
// tiebreak. They fall to the album name where gofi asks the server for one. [SortRandom] pages
// as it describes.
type AlbumSort int

// The album orders.
const (
	// SortAdded lists the most recently added albums first. It is the zero value, so a query
	// that names no order gets it. Every source supports it.
	SortAdded AlbumSort = iota
	// SortName lists albums by title, A to Z.
	SortName
	// SortArtist lists albums by album artist, A to Z, and each artist's albums by title.
	SortArtist
	// SortYear lists albums by release year with the oldest first, the order of a discography.
	// Albums of the same year follow by title where gofi sorts them or asks the server to. Where
	// gofi sorts albums itself, an album without a year counts as year 0 and comes first. A server
	// places such albums by its own rules.
	SortYear
	// SortPlays lists the most played albums first, by the play counts the source keeps. A
	// source without play counts does not support it.
	SortPlays
	// SortRandom lists albums in a random order. Servers shuffle again on every request, so the
	// pages of one listing would repeat some albums and skip others. A random listing therefore
	// holds one sample. The page at offset 0 holds up to [AlbumQuery.Limit] albums, with
	// [Page.Total] set to how many it holds. A page at any later offset is empty, with a Total of
	// [TotalUnknown]. Asking for the page at offset 0 again draws a new sample, such as after a
	// cache refresh.
	SortRandom
)

// ErrUnsupportedSort is returned by an album listing for an order its source cannot list in,
// before any request. It matches [errors.ErrUnsupported].
var ErrUnsupportedSort = fmt.Errorf("%w: album sort", errors.ErrUnsupported)

// String names the order, such as added or year.
//
// Returns:
//   - string: the name, or AlbumSort(n) for a value that names no order.
func (s AlbumSort) String() string {
	switch s {
	case SortAdded:
		return "added"
	case SortName:
		return "name"
	case SortArtist:
		return "artist"
	case SortYear:
		return "year"
	case SortPlays:
		return "plays"
	case SortRandom:
		return "random"
	default:
		return "AlbumSort(" + strconv.Itoa(int(s)) + ")"
	}
}
