// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"context"
	"iter"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// Pager asks a source for one page of a listing.
//
// Parameters:
//   - ctx: bounds the request.
//   - offset: how many rows come before the page.
//   - limit: the most rows the page holds.
//
// Returns:
//   - media.Page[T]: the page.
//   - error: why the page could not be loaded.
type Pager[T any] func(ctx context.Context, offset, limit int) (media.Page[T], error)

// PageMsg delivers one page of a listing, or why it could not be loaded.
type PageMsg[T any] struct {
	// Err is why the page could not be loaded, or nil.
	Err error
	// Key is the key of the source the page was asked of.
	Key string
	// Page is the page the source returned.
	Page media.Page[T]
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
	// window holds the rows that have loaded.
	window *paging.Window[T]
	// pager asks for a page, or is nil while the listing lists nothing.
	pager Pager[T]
	// wrap makes the view's own message of a page.
	wrap func(page PageMsg[T]) tea.Msg
	// key is the key of the source listed, or "" before any is.
	key string
	// pos is the cursor and the first visible row.
	pos paging.Position
	// rows is how many rows show at once, or 0 before the first resize.
	rows int
	// gen is the generation the listing belongs to, or 0 before any source is listed.
	gen uint64
}

// New returns a list that lists nothing until it is reset to a source.
//
// Parameters:
//   - wrap: makes the view's own message of a page, which the view's Update recognizes.
//
// Returns:
//   - *List[T]: the list.
func New[T any](wrap func(page PageMsg[T]) tea.Msg) *List[T] {
	return &List[T]{
		window: paging.NewWindow[T](paging.DefaultPageSize),
		pager:  nil,
		wrap:   wrap,
		key:    "",
		pos:    paging.Position{Cursor: 0, Offset: 0},
		rows:   0,
		gen:    0,
	}
}

// All returns the rows that have loaded.
//
// Returns:
//   - [iter.Seq][T]: the rows, in no particular order of pages.
func (l *List[T]) All() iter.Seq[T] {
	return l.window.All()
}

// Count formats how many rows the listing holds, as the panel's count shows it.
//
// Returns:
//   - string: the count, such as 1,046 or 500+, or "" while nothing has loaded.
func (l *List[T]) Count() string {
	return paging.CountText(l.window)
}

// Cursor returns the row the cursor is on.
//
// Returns:
//   - int: the cursor's row, from 0.
func (l *List[T]) Cursor() int {
	return l.pos.Cursor
}

// Focused returns the row under the cursor.
//
// Returns:
//   - T: the row.
//   - bool: whether the cursor is on a loaded row.
//
//nolint:ireturn // T is the concrete type the list holds, not an interface.
func (l *List[T]) Focused() (T, bool) {
	return l.window.Row(l.pos.Cursor)
}

// Gen returns the generation the listing belongs to.
//
// Returns:
//   - uint64: the generation, or 0 before any source is listed.
func (l *List[T]) Gen() uint64 {
	return l.gen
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
// cursor within the rows now known.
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
		l.window.Fail(msg.Index, msg.Err)

		return true
	}

	l.window.Store(msg.Index, msg.Page)
	l.follow()

	return true
}

// Length returns how many rows the listing holds.
//
// Returns:
//   - int: the rows known so far.
//   - bool: whether more may follow them.
func (l *List[T]) Length() (int, bool) {
	return l.window.Length()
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
//   - tea.Cmd: one command per missing page, each delivering the view's message of the page,
//     or nil when none is missing, the listing lists nothing, or it belongs to an older
//     generation, which the next reset replaces.
func (l *List[T]) Load(ctx context.Context, gen uint64) tea.Cmd {
	if l.pager == nil || gen != l.gen {
		return nil
	}

	pages := l.window.Missing(l.pos.Cursor, l.rows)

	cmds := make([]tea.Cmd, 0, len(pages))
	for _, index := range pages {
		cmds = append(cmds, l.ask(ctx, index))
	}

	return tea.Batch(cmds...)
}

// Move moves the cursor as a list key does, such as down or page down, and scrolls to show it.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
func (l *List[T]) Move(key string) {
	length, _ := l.window.Length()

	l.pos.Cursor = paging.Moved(l.pos.Cursor, length, l.rows, key)
	l.follow()
}

// Point puts the cursor on a row a click picked, keeping the rows that show where they are.
//
// Parameters:
//   - index: the row, from 0.
func (l *List[T]) Point(index int) {
	l.pos.Point(index, l.rows, l.window.Bound())
	l.follow()
}

// Position returns the cursor and the first visible row, as the update loop keeps them.
//
// Returns:
//   - paging.Position: the cursor and the first visible row.
func (l *List[T]) Position() paging.Position {
	return l.pos
}

// Reset starts a new listing of a source under a generation: it empties the rows and puts the
// cursor on the first one.
//
// Parameters:
//   - key: the key of the source.
//   - gen: the generation of the source set.
//   - pager: asks the source for a page, or nil for a source that lists none.
func (l *List[T]) Reset(key string, gen uint64, pager Pager[T]) {
	l.key, l.gen, l.pager = key, gen, pager
	l.pos = paging.Position{Cursor: 0, Offset: 0}

	l.window.Reset()
}

// Resize takes how many rows show at once, and keeps the cursor in view.
//
// Parameters:
//   - rows: how many rows fit.
func (l *List[T]) Resize(rows int) {
	l.rows = max(rows, 0)
	l.follow()
}

// Row returns a row of the listing.
//
// Parameters:
//   - i: the row, from 0.
//
// Returns:
//   - T: the row.
//   - bool: whether the row has loaded.
//
//nolint:ireturn // T is the concrete type the list holds, not an interface.
func (l *List[T]) Row(i int) (T, bool) {
	return l.window.Row(i)
}

// Visible returns where the cursor and the first visible row are for a panel that shows visible
// rows, scrolled to show the cursor. It changes nothing: the update loop keeps the position.
//
// Parameters:
//   - visible: how many rows the panel shows.
//
// Returns:
//   - paging.Position: the cursor and the first visible row.
func (l *List[T]) Visible(visible int) paging.Position {
	return paging.Position{
		Cursor: l.pos.Cursor,
		Offset: paging.Scrolled(l.pos.Offset, l.pos.Cursor, visible, l.window.Bound()),
	}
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
	gen, key, pager, size, wrap := l.gen, l.key, l.pager, l.window.Size(), l.wrap

	return func() tea.Msg {
		page, err := pager(ctx, index*size, size)

		return wrap(PageMsg[T]{Err: err, Key: key, Page: page, Index: index, Gen: gen})
	}
}

// follow keeps the cursor within the rows known so far and scrolls the list to show it.
func (l *List[T]) follow() {
	length, _ := l.window.Length()

	l.pos.Cursor = max(min(l.pos.Cursor, length-1), 0)
	l.pos.Offset = paging.Scrolled(l.pos.Offset, l.pos.Cursor, l.rows, l.window.Bound())
}
