// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Controls is the part of the playback controller the Queue view drives.
type Controls interface {
	// Jump plays the queue entry with id.
	Jump(ctx context.Context, id uint64) error
	// Remove deletes the queue entry with id.
	Remove(ctx context.Context, id uint64) error
	// Move moves the queue entry with id by offset places in the play order.
	Move(ctx context.Context, id uint64, offset int) error
	// Clear removes every queue entry except the current one.
	Clear(ctx context.Context) error
	// Reshuffle shuffles the entries up next once.
	Reshuffle(ctx context.Context) error
}

// Deps is what the Queue view drives and reads outside itself.
type Deps struct {
	// Ctrl receives the commands of the view's keys and clicks.
	Ctrl Controls
	// Call turns a controller call into a command that runs outside the update loop and reports
	// its failure.
	Call func(fn func(ctx context.Context) error) tea.Cmd
	// Gone reports how much of an entry its source lets gofi play, or is nil when nothing is
	// known of any entry.
	Gone func(key, ref string) media.Availability
	// State returns the latest playback snapshot, whose queue a key, a click or a scroll acts on.
	State func() *playback.State
}

// State is the state of the Queue view: the cursor, the scroll position and the way to the
// controller. It keeps no copy of the queue. Each draw and key press takes the latest snapshot.
type State struct {
	// deps is what the view drives and reads.
	deps Deps
	// cursor is the ID of the highlighted entry, so the cursor stays on it while the queue is
	// shuffled or entries above it are removed. It is 0 before the view first opens.
	cursor uint64
	// at is the position of the highlighted entry when the cursor last moved. When the entry
	// leaves the queue, the cursor takes the entry that moved into its place.
	at int
	// offset is the first visible row.
	offset int
	// rows is how many entries the list shows at once.
	rows int
}

// The playback controller has every method the Queue view calls.
var _ Controls = (*playback.Controller)(nil)

// New returns the state of a Queue view that has not opened yet.
//
// Parameters:
//   - deps: the controller the view's keys drive, how its calls run, and what is known of the
//     entries that cannot play.
//
// Returns:
//   - *State: the state, with the cursor on the first entry.
func New(deps Deps) *State {
	return &State{deps: deps, cursor: 0, at: 0, offset: 0, rows: 0}
}

// Fit takes how many entries a list without a header shows at once, such as the Up next panel.
//
// Parameters:
//   - rows: the entries the list shows.
func (s *State) Fit(rows int) {
	s.rows = max(rows, 0)
}

// Open puts the cursor on the playing entry, or on the first entry when nothing plays. It
// scrolls so the cursor sits in the middle of the list where the queue allows.
//
// Parameters:
//   - st: the playback state whose queue shows.
func (s *State) Open(st *playback.State) {
	at := max(st.Index(), 0)

	s.place(st, at)

	s.offset = min(max(at-s.rows/layout.Halves, 0), max(len(st.Queue)-s.rows, 0))
}

// Position returns where the cursor is in the queue: at its entry while the entry is queued,
// or else at the position it last had, kept within the queue.
//
// Parameters:
//   - st: the playback state whose queue shows.
//
// Returns:
//   - int: the cursor position, or 0 when the queue is empty.
func (s *State) Position(st *playback.State) int {
	at := slices.IndexFunc(st.Queue, func(e playback.Entry) bool { return e.ID == s.cursor })
	if at >= 0 {
		return at
	}

	return max(min(s.at, len(st.Queue)-1), 0)
}

// Resize takes the height of the panel the view draws in.
//
// Parameters:
//   - height: the panel height, border included.
func (s *State) Resize(height int) {
	s.rows = max(height-style.BorderCells-table.HeaderRows, 0)
}

// Rows returns how many entries the list shows at once, as the last resize or fit gave it.
//
// Returns:
//   - int: the entries.
func (s *State) Rows() int {
	return s.rows
}

// place puts the cursor on the entry at a position.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - at: the position, which an empty queue leaves without an entry.
func (s *State) place(st *playback.State, at int) {
	s.at, s.cursor = at, 0

	if at < len(st.Queue) {
		s.cursor = st.Queue[at].ID
	}
}

// top returns the first entry the list shows: the one that keeps the cursor in view, with no
// blank rows below the last entry.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - visible: how many entries the list shows.
//
// Returns:
//   - int: the position of the first visible entry.
func (s *State) top(st *playback.State, visible int) int {
	return paging.Scrolled(s.offset, s.Position(st), visible, len(st.Queue))
}

// unavailable reports whether an entry's source found it cannot play or plays it in part alone,
// as the YouTube source reports of a removed or private video. It sends no request.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - bool: whether the entry is known to be unavailable.
func (s *State) unavailable(item *playback.Item) bool {
	return s.deps.Gone != nil && s.deps.Gone(item.Source, item.Ref) != media.Available
}
