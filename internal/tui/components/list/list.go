// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"context"
	"iter"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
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
	// trail is how many rows follow the listing's last row once its end is known, which the
	// cursor reaches as it reaches the listing's own.
	trail int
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
		trail:  0,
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

// Bound returns how many rows the listing scrolls through: the rows it holds once its total is
// known, and no bound while more may follow.
//
// Returns:
//   - int: the rows, or [math.MaxInt] for no bound.
func (l *List[T]) Bound() int {
	return l.window.Bound()
}

// Clear empties the rows and keeps the cursor and the first visible row. It is for a listing
// that loads the same rows again, such as the local files after a scan.
func (l *List[T]) Clear() {
	l.window.Reset()
}

// Count formats how many rows the listing holds, as the panel's count shows it.
//
// Returns:
//   - string: the count, such as 1,046 or 500+, or "" while nothing has loaded.
func (l *List[T]) Count() string {
	return paging.CountText(l.window)
}

// Err returns why the listing failed to load a page, or nil while none failed.
//
// Returns:
//   - error: the failure.
func (l *List[T]) Err() error {
	return l.window.Err() //nolint:wrapcheck // The view's pager already wraps the failure it returns.
}

// Find returns the first loaded row that match reports, by its place in the listing.
//
// Parameters:
//   - match: reports whether a row is the one looked for.
//
// Returns:
//   - int: the row's place, or 0 when no loaded row matches.
//   - bool: whether a loaded row matches.
func (l *List[T]) Find(match func(row *T) bool) (int, bool) {
	return l.window.Find(match)
}

// Follow points the listing at a generation of the source it lists and at the pager that asks
// it now. It keeps the rows that have loaded and the cursor. It is for a listing that lives across
// generations of one source, such as one whose view lists again only when told to. A page asked
// under another generation is dropped as it lands.
//
// Parameters:
//   - key: the key of the source.
//   - gen: the current generation of the source set.
//   - pager: asks the source for a page, or nil for a source that lists none.
func (l *List[T]) Follow(key string, gen uint64, pager Pager[T]) {
	l.key, l.gen, l.pager = key, gen, pager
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

// Idle reports whether no page of the listing is in flight.
//
// Returns:
//   - bool: whether every page asked for has landed or failed.
func (l *List[T]) Idle() bool {
	return l.window.Idle()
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
	l.keepCursor()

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
//   - tea.Cmd: one command per missing page, each delivering the view's message of the page. It
//     is nil when none is missing or the listing lists nothing. It is also nil when the listing
//     belongs to an older generation, which the next reset replaces.
func (l *List[T]) Load(ctx context.Context, gen uint64) tea.Cmd {
	return l.LoadAround(ctx, gen, l.rows)
}

// LoadAround asks for the pages missing around the cursor for a view that shows visible rows,
// such as a grid of cards, under the generation's context.
//
// Parameters:
//   - ctx: the current generation's context, which bounds the requests.
//   - gen: the current generation of the source set.
//   - visible: how many rows the view shows around the cursor.
//
// Returns:
//   - tea.Cmd: one command per missing page, as [List.Load] gives them, or nil.
func (l *List[T]) LoadAround(ctx context.Context, gen uint64, visible int) tea.Cmd {
	if l.pager == nil || gen != l.gen {
		return nil
	}

	pages := l.window.Missing(l.pos.Cursor, visible)

	cmds := make([]tea.Cmd, 0, len(pages))
	for _, index := range pages {
		cmds = append(cmds, l.ask(ctx, index))
	}

	return tea.Batch(cmds...)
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
