// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package grid

import (
	"context"
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
)

// pageMsg is the message the test lists wrap their pages in.
type pageMsg struct {
	list.PageMsg[media.Album]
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
// [paging.DefaultPageSize] albums does. It fails the pages given.
//
// Parameters:
//   - albums: the albums the listing holds.
//   - total: the listing's total, as the source reports it.
//   - failed: the pages that fail.
//
// Returns:
//   - list.Pager[media.Album]: the pager.
func pagerOf(albums []media.Album, total int, failed ...int) list.Pager[media.Album] {
	return func(_ context.Context, offset, _ int) (media.Page[media.Album], error) {
		index := offset / paging.DefaultPageSize
		if slices.Contains(failed, index) {
			return media.Page[media.Album]{}, errRefused
		}

		first := min(index*paging.DefaultPageSize, len(albums))
		last := min(first+paging.DefaultPageSize, len(albums))

		return media.Page[media.Album]{Items: albums[first:last], Total: total}, nil
	}
}

// listOf returns a list of albums of the local files in generation 1 that asks pager for its pages,
// with nothing asked for yet.
//
// Parameters:
//   - pager: the pager.
//
// Returns:
//   - *list.List[media.Album]: the list.
func listOf(pager list.Pager[media.Album]) *list.List[media.Album] {
	l := list.New(func(page list.PageMsg[media.Album]) tea.Msg { return pageMsg{PageMsg: page} })
	l.Reset(source.LocalKey, testGen, pager)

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
			// Nothing else is asked.
		}
	}

	return pages
}

// asked runs the commands a load returned and returns the pages they asked for, in order,
// without landing them.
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
//   - *list.List[media.Album]: the list.
func boardList(t *testing.T) *list.List[media.Album] {
	t.Helper()

	l := listOf(pagerOf(designtest.BoardAlbums(), designtest.AlbumsCount))

	for _, msg := range run(l.Load(t.Context(), testGen)) {
		l.Land(&msg.PageMsg, testGen)
	}

	return l
}
