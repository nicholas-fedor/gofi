// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// State is the state of the Queue view: its cursor over the queue's entries and the way to the
// controller. It keeps no copy of the queue. Each draw and key press takes the latest snapshot.
type State struct {
	// cursor is the cursor with its scroll position, and the keys that act on its entry.
	cursor *table.QueueCursor
	// rt is what the view drives and reads.
	rt *view.Runtime
	// picked is the entries the user picked, by their IDs, so they keep to their entries as the
	// queue moves.
	picked paging.Selection[uint64]
}

// The Queue view is a tab's view.
var _ view.View = (*State)(nil)

// New returns the state of a Queue view that has not opened yet.
//
// Parameters:
//   - rt: the player the view's keys drive, how its calls run, the playback snapshots, and what is
//     known of the entries that cannot play.
//
// Returns:
//   - *State: the state, with the cursor on the first entry.
func New(rt *view.Runtime) *State {
	return &State{
		cursor: table.NewQueueCursor(rt.Player, rt.Call, rt.State), rt: rt, picked: paging.Selection[uint64]{},
	}
}

// Tab returns the Queue tab, which has no find and lists no source.
//
// The sidebar counts each source's albums while the tab shows.
//
// Returns:
//   - view.Tab: the tab.
func Tab() view.Tab {
	return view.Tab{
		Title: title, Icon: style.IconQueue, Find: catalog.KindAll, Count: sourcelist.CountAlbums,
		Number: view.TabQueue, Finds: false, Browses: false,
	}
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
	return []string{title}
}

// Focused returns the entry under the cursor.
//
// Returns:
//   - view.Row: the entry's row.
//   - bool: false for an empty queue.
func (s *State) Focused() (view.Row, bool) {
	st := s.rt.State()
	if len(st.Queue) == 0 {
		return view.Row{}, false
	}

	return view.ItemRow(&st.Queue[s.cursor.Position(st)].Item), true
}

// Help returns the keys that change the queue, which the help overlay names after the global
// groups.
//
// Returns:
//   - keymap.Group: the QUEUE group.
func (s *State) Help() keymap.Group {
	return keymap.Group{Title: helpTitle, Entries: []keymap.Entry{
		{
			Caps: keymap.MoveUp + " " + keymap.MoveDown, Text: "move",
			Keys: []string{
				keymap.MoveUp, keymap.MoveDown, keymap.MoveUpShift, keymap.MoveDownShift,
			},
		},
		{Caps: keymap.Remove, Text: "remove", Keys: []string{keymap.Remove}},
		{Caps: keymap.Clear, Text: "clear", Keys: []string{keymap.Clear}},
		{Caps: keymap.ShuffleQueue, Text: "shuffle", Keys: []string{keymap.ShuffleQueue, keymap.ShuffleQueueShift}},
	}}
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
	s.cursor.Open()

	return nil
}

// Picked returns the entries the user picked, in play order, which the shared keys act on.
//
// Returns:
//   - []view.Row: the rows of the entries still queued, or nil while none is picked.
func (s *State) Picked() []view.Row {
	var rows []view.Row

	queued := s.rt.State().Queue

	for i := range queued {
		if s.picked.Has(queued[i].ID) {
			rows = append(rows, view.ItemRow(&queued[i].Item))
		}
	}

	return rows
}

// Resize takes the panel the view draws in. The list shows as many entries as fit below the
// header, inside the border.
//
// Parameters:
//   - area: the panel, border included.
//
// Returns:
//   - tea.Cmd: always nil.
func (s *State) Resize(area layout.Rect) tea.Cmd {
	s.cursor.Fit(area.Height - style.BorderCells - table.HeaderRows)

	return nil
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

// Warms returns what the warms follow while the Queue view shows, which is the entry under the
// cursor.
//
// An empty queue shows no entry, so its row is the zero target.
//
// Returns:
//   - warm.Shown: the entry as the row to warm.
func (s *State) Warms() warm.Shown {
	shown := warm.Shown{Row: warm.Target{}, Opened: warm.Target{}, First: warm.Target{}, Loaded: false}

	if row, ok := s.Focused(); ok {
		shown.Row = warm.Target{Source: row.Item.Source, Ref: row.Item.Ref}
	}

	return shown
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
