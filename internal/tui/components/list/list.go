// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"context"
	"iter"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
)

// Pager asks a source for one page of a listing.
//
// Parameters:
//   - ctx: bounds the request.
//   - offset: how many rows come before the page.
//   - limit: the most rows the page holds.
//
// Returns:
//   - catalog.Page[T]: the page.
//   - error: why the page could not be loaded.
type Pager[T any] func(ctx context.Context, offset, limit int) (catalog.Page[T], error)

// PageMsg delivers one page of a listing, or why it could not be loaded.
type PageMsg[T any] struct {
	// Err is why the page could not be loaded, or nil.
	Err error
	// Key is the key of the source the page was asked of.
	Key string
	// Page is the page the source returned.
	Page catalog.Page[T]
	// Index is the index of the page in the listing.
	Index int
	// Gen is the generation of the source set the page was asked for in.
	Gen uint64
}

// List is a paged listing of one source under one generation: the rows that have loaded, the
// cursor and the first visible row. Its pages load outside the update loop and come back as the
// message its view wraps each [PageMsg] in, so no other view takes them. A page of another source
// or generation is dropped, so the pages of an old listing never land in a new one.
//
// It holds no lock, so only the update loop may use it.
type List[T any] struct {
	// Window holds the rows that have loaded.
	//
	// The views read the rows through it. They reset it only to list the same rows again. Its
	// pages land only through Load and Land.
	*catalog.Window[T]

	// pager asks for a page, or is nil while the listing lists nothing.
	pager Pager[T]
	// wrap makes the view's own message of a page.
	wrap func(page PageMsg[T]) tea.Msg
	// held reports whether a row is the one the cursor goes back to once it loads, after Refresh
	// emptied the rows. It is nil while the cursor waits for no row.
	held func(row *T) bool
	// Selection is the rows the user picked.
	//
	// The views read it and clear it. The list's keys and clicks pick the rows, since they move the
	// cursor too.
	Selection paging.Selection[int]
	// key is the key of the source listed, or "" before any is.
	key string
	// pos is the cursor and the first visible row.
	pos paging.Position
	// paging is how the listed source's listings load: the rows a page holds and whether the
	// source answers from this computer.
	paging catalog.Paging
	// rows is how many rows show at once, or 0 before the first resize.
	rows int
	// trail is how many rows follow the listing's last row once its end is known, which the
	// cursor reaches as it reaches the listing's own.
	trail int
	// gen is the generation the listing belongs to, or 0 before any source is listed.
	gen uint64
}

// nearRows is how many rows beyond a window on each side count as near what shows, as far as a
// listing loads ahead of the cursor.
const nearRows = 50

// New returns a list that lists nothing until it is reset to a source.
//
// Parameters:
//   - wrap: makes the view's own message of a page, which the view's Update recognizes.
//
// Returns:
//   - *List[T]: the list.
func New[T any](wrap func(page PageMsg[T]) tea.Msg) *List[T] {
	return &List[T]{
		Window:    catalog.NewWindow[T](catalog.DefaultPageSize),
		pager:     nil,
		wrap:      wrap,
		key:       "",
		pos:       paging.Position{Cursor: 0, Offset: 0, Free: false},
		Selection: paging.Selection[int]{},
		rows:      0,
		trail:     0,
		gen:       0,
		paging:    catalog.Paging{Rows: 0, Local: false},
		held:      nil,
	}
}

// Count formats how many rows the listing holds, as the panel's count shows it.
//
// Returns:
//   - string: the count, such as 1,046 or 500+, or "" while nothing has loaded.
func (l *List[T]) Count() string {
	return paging.CountText(l.Window)
}

// Follow points the listing at a generation of the source it lists and at the pager that asks
// it now. It keeps the rows that have loaded and the cursor, unless the source's pages hold
// another number of rows, which empties the rows. It is for a listing that lives across
// generations of one source, such as one whose view lists again only when told to. A page asked
// under another generation is dropped as it lands.
//
// Parameters:
//   - key: the key of the source.
//   - gen: the current generation of the source set.
//   - pager: asks the source for a page, or nil for a source that lists none.
//   - pages: how the source's listings load.
func (l *List[T]) Follow(key string, gen uint64, pager Pager[T], pages catalog.Paging) {
	l.key, l.gen, l.pager = key, gen, pager
	l.page(pages)
}

// Focused returns the row under the cursor.
//
// Returns:
//   - T: the row.
//   - bool: whether the cursor is on a loaded row.
//
//nolint:ireturn // T is the concrete type the list holds, not an interface.
func (l *List[T]) Focused() (T, bool) {
	return l.Row(l.pos.Cursor)
}

// Gen returns the generation the listing belongs to.
//
// Returns:
//   - uint64: the generation, or 0 before any source is listed.
func (l *List[T]) Gen() uint64 {
	return l.gen
}

// Holding reports whether the cursor still waits for the row [List.Refresh] held, so the row under
// it is not yet the one it settles on.
//
// Returns:
//   - bool: whether the cursor waits for its row.
func (l *List[T]) Holding() bool {
	return l.held != nil
}

// Key returns the key of the source listed.
//
// Returns:
//   - string: the key, or "" before any source is listed.
func (l *List[T]) Key() string {
	return l.key
}

// Land takes in a page of the listing, as the current generation of the source set sees it. A
// page of another source or generation, or any page while the listing lists nothing, is dropped.
// A page that failed marks the listing failed from its first row. A page that loaded keeps the
// cursor within the rows now known, and puts it back on the row [List.Refresh] held once the page
// holds that row.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//   - gen: the current generation of the source set.
//
// Returns:
//   - bool: whether the page was the listing's, so the caller acts on its outcome.
func (l *List[T]) Land(msg *PageMsg[T], gen uint64) bool {
	if l.pager == nil || msg.Gen != gen || msg.Gen != l.gen || msg.Key != l.key {
		return false
	}

	if msg.Err != nil {
		l.Fail(msg.Index, msg.Err)

		l.held = nil

		return true
	}

	l.Store(msg.Index, msg.Page)
	l.keepCursor()
	l.rejoin()

	return true
}

// Lists reports whether the listing asks a source for its rows.
//
// Returns:
//   - bool: false before any source is listed, and while the listed source lists none.
func (l *List[T]) Lists() bool {
	return l.pager != nil
}

// Load asks for the pages missing around the cursor, under the generation's context.
//
// Parameters:
//   - ctx: the current generation's context, which bounds the requests.
//   - gen: the current generation of the source set.
//
// Returns:
//   - tea.Cmd: one command per missing page, each delivering the view's message of the page. It
//     is nil when none is missing or the listing lists nothing. It is also nil when the listing
//     belongs to an older generation, which the next reset replaces.
func (l *List[T]) Load(ctx context.Context, gen uint64) tea.Cmd {
	return l.LoadAround(ctx, gen, l.rows)
}

// LoadAround asks for the pages missing around the cursor for a view that shows visible rows,
// such as a grid of cards, under the generation's context. While a scrollbar or the wheel has moved
// the window away from the cursor, it asks for the pages around the window instead.
//
// Parameters:
//   - ctx: the current generation's context, which bounds the requests.
//   - gen: the current generation of the source set.
//   - visible: how many rows the view shows at once.
//
// Returns:
//   - tea.Cmd: one command per page asked for, as [List.Load] gives them, or nil.
func (l *List[T]) LoadAround(ctx context.Context, gen uint64, visible int) tea.Cmd {
	if l.pager == nil || gen != l.gen {
		return nil
	}

	around := l.pos.Cursor
	if l.pos.Free {
		around = l.pos.Offset
	}

	pages := l.Missing(around, visible)

	// Once every page around the cursor has landed without the held row, the row is not near
	// enough to find, and the cursor stays where it is.
	if len(pages) == 0 && l.Idle() {
		l.held = nil
	}

	cmds := make([]tea.Cmd, 0, len(pages))
	for _, index := range pages {
		cmds = append(cmds, l.ask(ctx, index))
	}

	return tea.Batch(cmds...)
}

// LoadFor returns what loads the rows the window a scrollbar asked for misses. A list whose
// source answers from this computer loads as the thumb moves. Any other list waits while a drag
// still moves the thumb, so a fast drag asks its source for none of the rows it passes, only for
// the window where the thumb rests.
//
// Parameters:
//   - to: the window the scrollbar asked for.
//   - load: returns the view's loads for the list's window.
//
// Returns:
//   - tea.Cmd: the loads, or nil while the thumb moves over a list that waits.
func (l *List[T]) LoadFor(to scrollbar.To, load func() tea.Cmd) tea.Cmd {
	if to.Moving && !l.paging.Local {
		return nil
	}

	return load()
}

// Near yields the loaded rows the list shows and those within reach of them: the rows from one
// window and 50 rows before the cursor to as many after it, or around the window while a scrollbar
// or the wheel has moved it away from the cursor. A view asks about these rows alone, such as
// which are favorites, however many rows the listing has loaded.
//
// Returns:
//   - [iter.Seq]: the rows, in listing order.
func (l *List[T]) Near() iter.Seq[T] {
	around := l.pos.Cursor
	if l.pos.Free {
		around = l.pos.Offset
	}

	reach := max(l.rows, 0) + nearRows

	return func(yield func(T) bool) {
		for i := max(around-reach, 0); i <= around+reach; i++ {
			if row, ok := l.Row(i); ok && !yield(row) {
				return
			}
		}
	}
}

// Refresh lists the same listing again in place under a generation, as after the source's rows
// changed behind the view. It empties the rows and keeps the cursor and the window where they
// are. The cursor goes back to the row it was on once that row loads among the rows around it,
// since rows added or removed before it move it by a few rows. It drops the rows the user picked,
// which are kept by their place in the listing.
//
// Parameters:
//   - gen: the current generation of the source set.
//   - same: reports whether a loaded row is the one the cursor was on.
func (l *List[T]) Refresh(gen uint64, same func(held, row *T) bool) {
	l.held = nil

	if row, ok := l.Focused(); ok {
		l.held = func(other *T) bool { return same(&row, other) }
	}

	l.gen = gen

	l.Selection.Clear()
	l.Window.Reset()
}

// Reset starts a new listing of a source under a generation: it empties the rows, drops the rows
// the user picked and puts the cursor on the first one.
//
// Parameters:
//   - key: the key of the source.
//   - gen: the generation of the source set.
//   - pager: asks the source for a page, or nil for a source that lists none.
//   - pages: how the source's listings load.
func (l *List[T]) Reset(key string, gen uint64, pager Pager[T], pages catalog.Paging) {
	l.key, l.gen, l.pager, l.held = key, gen, pager, nil
	l.pos = paging.Position{Cursor: 0, Offset: 0, Free: false}

	l.Selection.Clear()
	l.Window.Reset()
	l.page(pages)
}

// ask returns the command that asks the source for one page of the listing.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - index: the index of the page, which the answer carries.
//
// Returns:
//   - tea.Cmd: the command, which delivers the view's message of the page.
func (l *List[T]) ask(ctx context.Context, index int) tea.Cmd {
	gen, key, pager, size, wrap := l.gen, l.key, l.pager, l.Size(), l.wrap

	return func() tea.Msg {
		page, err := pager(ctx, index*size, size)

		return wrap(PageMsg[T]{Err: err, Key: key, Page: page, Index: index, Gen: gen})
	}
}

// page takes how the source's listings load. A page size other than the window's empties the
// rows, since the loaded pages no longer line up.
//
// Parameters:
//   - pages: how the source's listings load.
func (l *List[T]) page(pages catalog.Paging) {
	l.paging = pages

	if pages.PageRows() != l.Size() {
		l.Window = catalog.NewWindow[T](pages.PageRows())
	}
}

// rejoin puts the cursor back on the row Refresh held, once a loaded row is that row.
func (l *List[T]) rejoin() {
	if l.held == nil {
		return
	}

	index, ok := l.Find(l.held)
	if !ok {
		return
	}

	l.held = nil

	l.Point(index)
}
