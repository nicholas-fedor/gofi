// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package grid

import (
	"context"
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
)

// pageMsg is the message the test lists wrap their pages in.
type pageMsg struct {
	list.PageMsg[catalog.Album]
}

// testGen is the generation the test listings belong to.
const testGen = 1

// Main panels of the design boards, border included.
const (
	// compactWidth is the width of the compact layout's main panel at 80x24.
	compactWidth = 80
	// compactHeight is the height of the compact layout's main panel at 80x24.
	compactHeight = 17
	// fullWidth is the width of the full layout's main panel at 120x36.
	fullWidth = 96
	// fullHeight is the height of the full layout's main panel at 120x36.
	fullHeight = 29
)

// errRefused is the failure the test pagers give.
var errRefused = errors.New("refused")

// pagerOf returns a pager that serves the pages of a listing of albums as a source with pages of
// [catalog.DefaultPageSize] albums does. It fails the pages given.
//
// Parameters:
//   - albums: the albums of the listing.
//   - total: the listing's total, as the source reports it.
//   - failed: the pages that fail.
//
// Returns:
//   - list.Pager[catalog.Album]: the pager.
func pagerOf(albums []catalog.Album, total int, failed ...int) list.Pager[catalog.Album] {
	return func(_ context.Context, offset, _ int) (catalog.Page[catalog.Album], error) {
		index := offset / catalog.DefaultPageSize
		if slices.Contains(failed, index) {
			return catalog.Page[catalog.Album]{}, errRefused
		}

		first := min(index*catalog.DefaultPageSize, len(albums))
		last := min(first+catalog.DefaultPageSize, len(albums))

		return catalog.Page[catalog.Album]{Items: albums[first:last], Total: total}, nil
	}
}

// listOf returns a list of albums of the local files in generation 1 that loads its pages from
// the pager, with nothing asked for yet. It loads only the pages around what shows. The pages a
// test finds asked for are then the grid's alone.
//
// Parameters:
//   - pager: the pager.
//
// Returns:
//   - *list.List[catalog.Album]: the list.
func listOf(pager list.Pager[catalog.Album]) *list.List[catalog.Album] {
	l := list.New(func(page list.PageMsg[catalog.Album]) tea.Msg { return pageMsg{PageMsg: page} })
	l.Reset(source.LocalKey, testGen, pager, catalog.Paging{})

	return l
}

// run runs commands and the batches they return, and returns the pages they deliver.
//
// Parameters:
//   - cmd: the commands.
//
// Returns:
//   - []pageMsg: the pages.
func run(cmd tea.Cmd) []pageMsg {
	var pages []pageMsg

	for queue := []tea.Cmd{cmd}; len(queue) > 0; queue = queue[1:] {
		if queue[0] == nil {
			continue
		}

		switch msg := queue[0]().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case pageMsg:
			pages = append(pages, msg)
		default:
			// Other messages are not pages.
		}
	}

	return pages
}

// asked runs the commands a load returned and returns the pages they asked for, in order,
// without storing them in the list.
//
// Parameters:
//   - cmd: the commands.
//
// Returns:
//   - []int: the indexes of the pages.
func asked(cmd tea.Cmd) []int {
	msgs := run(cmd)
	pages := make([]int, 0, len(msgs))

	for _, msg := range msgs {
		pages = append(pages, msg.Index)
	}

	slices.Sort(pages)

	return pages
}

// boardList returns the design albums with the first page loaded and the total known, as the
// boards list them.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *list.List[catalog.Album]: the list.
func boardList(t *testing.T) *list.List[catalog.Album] {
	t.Helper()

	l := listOf(pagerOf(library.BoardAlbums(), library.AlbumsCount))

	for _, msg := range run(l.Load(t.Context(), testGen)) {
		l.Land(&msg.PageMsg, testGen)
	}

	return l
}
