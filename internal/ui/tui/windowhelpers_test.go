// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// errWindowLoad stands in for a source that cannot be reached.
var errWindowLoad = errors.New("connection refused")

// sourcePage returns one page of a listing as a source with pages of [paging.DefaultPageSize]
// rows returns it. Each row holds its own index, so a lookup shows where its value came from.
//
// Parameters:
//   - index: the index of the page.
//   - length: how many rows the listing holds.
//   - reported: the total the source reports, or [sources.TotalUnknown].
//
// Returns:
//   - sources.Page[int]: the page.
func sourcePage(index, length, reported int) sources.Page[int] {
	first := index * paging.DefaultPageSize

	items := make([]int, max(min(paging.DefaultPageSize, length-first), 0))
	for i := range items {
		items[i] = first + i
	}

	return sources.Page[int]{Items: items, Total: reported}
}

// deliver lands a page in win as a fetch that Missing asked for would.
//
// Parameters:
//   - win: the window.
//   - index: the index of the page.
//   - page: the page the source returned.
func deliver[T any](win *paging.Window[T], index int, page sources.Page[T]) {
	win.Request(index)
	win.Store(index, page)
}

// loadedWindow returns a window of [paging.DefaultPageSize] rows per page with pages of a listing
// landed in the order given.
//
// Parameters:
//   - length: how many rows the listing holds.
//   - reported: the total the source reports, or [sources.TotalUnknown].
//   - loaded: the indexes of the pages to land, in order.
//
// Returns:
//   - *paging.Window[int]: the window, with nothing in flight.
func loadedWindow(length, reported int, loaded ...int) *paging.Window[int] {
	win := paging.NewWindow[int](paging.DefaultPageSize)
	for _, index := range loaded {
		deliver(win, index, sourcePage(index, length, reported))
	}

	return win
}
