// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// State is the state of the Queue view: the cursor, the scroll position and the way to the
// controller. It keeps no copy of the queue. Each draw and key press takes the latest snapshot.
type State struct {
	// rt is what the view drives and reads.
	rt *panel.Runtime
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

// The Queue view is a tab's view.
var _ panel.View = (*State)(nil)

// New returns the state of a Queue view that has not opened yet.
//
// Parameters:
//   - rt: the player the view's keys drive, how its calls run, the playback snapshots, and what is
//     known of the entries that cannot play.
//
// Returns:
//   - *State: the state, with the cursor on the first entry.
func New(rt *panel.Runtime) *State {
	return &State{rt: rt, cursor: 0, at: 0, offset: 0, rows: 0}
}

// Art returns no art tiles, since the Queue view shows no cover.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - []artwork.Want: always nil.
func (s *State) Art(layout.Rect) []artwork.Want {
	return nil
}

// Crumbs returns the view's title, its place in the breadcrumb.
//
// Returns:
//   - []string: the title.
func (s *State) Crumbs() []string {
	return []string{Title}
}

// Fit takes how many entries a list without a header shows at once, such as the Up next panel.
//
// Parameters:
//   - rows: the entries the list shows.
func (s *State) Fit(rows int) {
	s.rows = max(rows, 0)
}

// Focused returns the entry under the cursor.
//
// Returns:
//   - panel.Row: the entry's row.
//   - bool: false for an empty queue.
func (s *State) Focused() (panel.Row, bool) {
	st := s.rt.State()
	if len(st.Queue) == 0 {
		return panel.Row{}, false
	}

	return panel.ItemRow(&st.Queue[s.Position(st)].Item), true
}

// Marked appends the keys of the entries the queue holds: a radio stream's under its address, as
// [favorites.StreamKey] gives it, and a track's as a track.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the queue's.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	st := s.rt.State()

	for i := range st.Queue {
		item := &st.Queue[i].Item

		if stations.IsStation(item) {
			keys = append(keys, favorites.StreamKey(item.Ref))
		} else {
			keys = append(keys, favorites.TrackKey(item.Source, item.Ref))
		}
	}

	return keys
}

// Menu reports whether the view shows an open menu, which the Queue view never does.
//
// Returns:
//   - bool: always false.
func (s *State) Menu() bool {
	return false
}

// Open puts the cursor on the playing entry, or on the first entry when nothing plays. It
// scrolls so the cursor sits in the middle of the list where the queue allows.
//
// Returns:
//   - tea.Cmd: always nil.
func (s *State) Open() tea.Cmd {
	st := s.rt.State()
	at := max(st.Index(), 0)

	s.place(st, at)

	s.offset = min(max(at-s.rows/layout.Halves, 0), max(len(st.Queue)-s.rows, 0))

	return nil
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
	at := slices.IndexFunc(st.Queue, func(e queue.Entry) bool { return e.ID == s.cursor })
	if at >= 0 {
		return at
	}

	return max(min(s.at, len(st.Queue)-1), 0)
}

// Resize takes the panel the view draws in.
//
// Parameters:
//   - area: the panel, border included.
//
// Returns:
//   - tea.Cmd: always nil.
func (s *State) Resize(area layout.Rect) tea.Cmd {
	s.rows = max(area.Height-style.BorderCells-table.HeaderRows, 0)

	return nil
}

// Rows returns how many entries the list shows at once, as the last resize or fit gave it.
//
// Returns:
//   - int: the entries.
func (s *State) Rows() int {
	return s.rows
}

// Typing reports whether a field of the view has the focus, which the Queue view never has, since
// it shows no field.
//
// Returns:
//   - bool: always false.
func (s *State) Typing() bool {
	return false
}

// Update takes no message, since the Queue view sends none of its own.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: always false.
func (s *State) Update(tea.Msg) (tea.Cmd, bool) {
	return nil, false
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
func (s *State) unavailable(item *queue.Item) bool {
	return s.rt.Gone != nil && s.rt.Gone(item.Source, item.Ref) != catalog.Available
}
