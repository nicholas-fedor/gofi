// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
)

// errWindowLoad stands in for a source that cannot be reached.
var errWindowLoad = errors.New("connection refused")

// sourcePage returns one page of a listing as a source with pages of [paging.DefaultPageSize]
// rows returns it. Each row holds its own index, so a lookup shows where its value came from.
//
// Parameters:
//   - index: the index of the page.
//   - length: how many rows the listing holds.
//   - reported: the total the source reports, or [catalog.TotalUnknown].
//
// Returns:
//   - catalog.Page[int]: the page.
func sourcePage(index, length, reported int) catalog.Page[int] {
	first := index * paging.DefaultPageSize

	items := make([]int, max(min(paging.DefaultPageSize, length-first), 0))
	for i := range items {
		items[i] = first + i
	}

	return catalog.Page[int]{Items: items, Total: reported}
}

// deliver lands a page in win as a fetch that Missing asked for would.
//
// Parameters:
//   - win: the window.
//   - index: the index of the page.
//   - page: the page the source returned.
func deliver[T any](win *paging.Window[T], index int, page catalog.Page[T]) {
	win.Request(index)
	win.Store(index, page)
}
