// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// ask returns the command that requests one page of the listing from the source.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - index: the index of the page, which the answer includes.
//
// Returns:
//   - tea.Cmd: the command, which delivers the view's message of the page.
//
//nolint:contextcheck // The listing's context derives from the one given for its first page.
func (l *List[T]) ask(ctx context.Context, index int) tea.Cmd {
	if l.asking == nil {
		//nolint:fatcontext,gosec // Each listing derives from the generation's context, and its stop ends it.
		l.asking, l.stop = context.WithCancel(ctx)
	}

	asking, gen, run, key, pager, size, wrap := l.asking, l.gen, l.run, l.key, l.pager, l.Size(), l.wrap

	return func() tea.Msg {
		page, err := pager(asking, index*size, size)

		return wrap(PageMsg[T]{Err: err, Key: key, Page: page, Index: index, Gen: gen, Run: run})
	}
}

// endRequests ends the requests of the pages this listing asked for.
//
// Returns:
//   - bool: whether a page was asked for, and so may still land.
func (l *List[T]) endRequests() bool {
	if l.stop == nil {
		return false
	}

	l.stop()

	//nolint:fatcontext // The next listing derives its own from the generation's.
	l.asking, l.stop = nil, nil

	return true
}

// startOver counts a new listing once the rows have been emptied, when a page of the one before was
// asked for and may still land, and ends the requests of that listing.
func (l *List[T]) startOver() {
	if l.endRequests() {
		l.run++
	}
}
