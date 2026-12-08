// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// listedSource is a source the Playlists view lists: its key, its display name and its playlists.
type listedSource struct {
	// Lists is the browser of the source's playlists and their tracks.
	Lists source.PlaylistBrowser
	// Editor changes the source's playlists, or is nil for a source whose playlists gofi cannot
	// change, such as gofi's own lists, which [Deps] edits.
	Editor source.PlaylistEditor
	// Warm knows which of the source's tracks cannot play, or is nil for a source that never
	// finds out ahead of playing.
	Warm source.Warmer
	// Refresh drops what the source's browser keeps, so its listings are asked for again, or is
	// nil for a source that keeps nothing.
	Refresh func()
	// Key is the source's key, such as "gofi" or "youtube:4".
	Key string
	// Name is the source's display name, such as "Navidrome".
	Name string
	// Sorts are the orders the source lists its playlists in, in menu order, its default first.
	Sorts []catalog.PlaylistSort
	// Paging is how the source's listing of playlists loads.
	Paging catalog.Paging
	// Count is how many playlists the source keeps, once Counted.
	Count int
	// Status is what the last call said about the source.
	Status source.Status
	// Counted reports whether Count is known.
	Counted bool
}

// Lineup is the sources as the Playlists view lists them, kept current as they change.
type Lineup interface {
	// PlaylistSources returns the sources that keep playlists, in the order of the source menu.
	PlaylistSources() []source.Connection
	// PlaylistTotal returns how many playlists the source with key keeps, and whether a listing
	// has counted them.
	PlaylistTotal(key string) (int, bool)
}

// Deps is what the Playlists view lists from and drives outside itself.
type Deps struct {
	// Library is gofi's own playlists, whose keys edit them, or nil while gofi keeps none.
	Library detail.Library
	// Builtins lists the rows of gofi's built-in lists, Favorites and Recently played, which
	// gofi's own playlists list first. It is nil while gofi keeps no playlists.
	Builtins detail.Builtins
	// Sources lists the sources the view lists, in its source menu's order.
	Sources Lineup
	// Load turns a load of a playlist's tracks for a key into a command that runs outside the
	// update loop: items loads them as queue items, and act hands them to the controller.
	//
	// The command reports how both went for the source with key in the lineup's generation gen.
	// When the tracks do not load, the failure shows as "Could not load playlist".
	Load view.Loader
	// SourceName names a source as the sidebar lists it, for the rows of gofi's own lists.
	SourceName func(key string) string
	// Kinds declares which kinds of source play videos, whose playlists count videos. It is nil to
	// declare none.
	Kinds accounts.Declarer
	// Stations finds the stations of Favorites and Recently played, which enter plays, or is nil
	// while gofi keeps no stations here.
	Stations detail.StationFinder
}

// State is the state of the Playlists view. It holds the source it lists, which it chooses apart
// from the active source of the Albums, Artists and Tracks views. It holds its listing of that
// source's playlists and the playlist detail that opens from it. Its requests run under a
// generation of their own, so switching the active source never cancels them. Choosing another
// playlist source or refreshing it cancels the requests before it.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// deps is what the view lists from and drives beside the runtime.
	deps Deps
	// ctx bounds the requests of the current generation.
	ctx context.Context //nolint:containedctx // A generation's requests stop together when the next one starts.
	// rt is the view's access to the lineup, the player, the clock and the TUI.
	rt *view.Runtime
	// cancel ends ctx.
	cancel context.CancelFunc
	// playlists lists the source's playlists under the view's own generation.
	playlists *list.List[catalog.Playlist]
	// detail is the playlist detail, which shows in place of the listing while it is open, or nil
	// while the listing shows.
	detail *detail.Detail
	// editor changes the playlists of the source the view lists, or is nil for gofi's own lists
	// and a source whose playlists gofi cannot change.
	editor source.PlaylistEditor
	// opening is the Ref of the built-in list whose detail opens once its row loads, or "".
	opening string
	// key is the key of the source the view lists, or "" until the view first opens.
	key string
	// source is the display name of the source the view lists, such as "Navidrome".
	source string
	// pickers is the source and sort pickers in the listing's top border, with their menus.
	pickers menu.Pickers
	// order is the order chosen last in the sort menu, which stays for the session, with the
	// orders the listed source offers. Before any is chosen, each source lists in its default.
	order menu.Order[catalog.PlaylistSort]
	// grid is the cover grid, which shows in place of the list while it is on.
	grid grid.State
	// gen counts the generations, starting at 1.
	gen uint64
	// height is the height of the main panel, including its border, which the detail fits.
	height int
	// creates reports whether the list ends with a row that creates a playlist, as the list of
	// gofi's own playlists and of a source with an editor does once it has loaded.
	creates bool
}

// sources is the source side of the Playlists view's pickers. Its source menu offers the sources
// that keep playlists, each with its playlist count, and a pick or a step lists another of them
// in the view alone, apart from the active source the other tabs list.
type sources struct {
	// state is the view.
	state *State
}

// The Playlists view is a tab's view.
var _ view.View = (*State)(nil)

// The follower serves the Playlists view the sources that keep playlists.
var _ Lineup = (*sourcelist.Follower)(nil)

// The Playlists view's sources serve its pickers.
var _ menu.Sources = sources{state: nil}

// New returns the Playlists view with no source chosen yet and its first generation started.
//
// Parameters:
//   - rt: the context the generations derive from, the lineup the view reports to, the player
//     its keys drive, how its work and calls run, which tracks cannot play, and the clock.
//   - deps: gofi's own playlists, the sources it lists, how its loads run, and the sources'
//     names.
//
// Returns:
//   - *State: the view.
func New(rt *view.Runtime, deps Deps) *State {
	ctx, cancel := context.WithCancel(rt.Ctx)

	state := &State{
		rt: rt, deps: deps, ctx: ctx, cancel: cancel, key: "", gen: 1, detail: nil, editor: nil, opening: "",
		playlists: list.New(func(page list.PageMsg[catalog.Playlist]) tea.Msg { return pageMsg{PageMsg: page} }),
		source:    "", grid: grid.New(), pickers: menu.Pickers{}, height: 0, creates: false,
		order: menu.NewOrder(catalog.PlaylistSort(0)),
	}

	state.pickers = menu.NewPickers(sources{state: state}, sorts{state: state})

	return state
}

// Tab returns the Playlists tab, which finds playlists and has the sidebar count each source's
// playlists.
//
// Returns:
//   - view.Tab: the tab.
func Tab() view.Tab {
	return view.Tab{
		Title: title, Icon: style.IconPlaylists, Find: catalog.KindPlaylists, Count: sourcelist.CountPlaylists,
		Number: view.TabPlaylists, Finds: true, Browses: false,
	}
}

// Help returns the keys of its own the view takes, which the help overlay names after the global
// groups. Over gofi's own lists, those are the keys that keep the user's playlists. While a detail
// shows, they are the detail's. Over another source's playlists there are none.
//
// Returns:
//   - keymap.Group: the group, with no entries when the view takes no keys of its own.
func (s *State) Help() keymap.Group {
	switch {
	case s.detail != nil:
		return s.detail.Help()
	case s.editsList():
		return keymap.Group{Title: helpTitle, Entries: []keymap.Entry{
			{Caps: keymap.New, Text: "new playlist", Keys: []string{keymap.New}},
			{Caps: keymap.Edit, Text: "rename", Keys: []string{keymap.Edit}},
			{Caps: keymap.Remove, Text: "delete", Keys: []string{keymap.Remove}},
		}}
	default:
		return keymap.Group{Title: "", Entries: nil}
	}
}

// Warms returns what the warms follow while the Playlists view shows: the row under the cursor of
// the playlist detail, and the playlist the detail shows with its first track.
//
// The listing shows no row the warms follow, so while no detail shows every target is the zero
// target.
//
// Returns:
//   - warm.Shown: the detail's row, its playlist, its first track and whether its tracks loaded.
func (s *State) Warms() warm.Shown {
	shown := warm.Shown{Row: warm.Target{}, Opened: warm.Target{}, First: warm.Target{}, Loaded: false}

	if row, ok := s.Focused(); ok {
		shown.Row = warm.Target{Source: row.Track.Source, Ref: row.Track.Ref}
	}

	playlist, ok := s.opened()
	if !ok {
		return shown
	}

	shown.Opened, shown.Loaded = warm.Target{Source: playlist.Source, Ref: playlist.Ref}, s.loaded()

	for track := range s.tracks() {
		shown.First = warm.Target{Source: track.Source, Ref: track.Ref}

		break
	}

	return shown
}

// Choices returns the sources that keep playlists, in the source menu's order, each as its entry
// draws.
//
// Returns:
//   - []menu.SourceEntry: the sources.
func (o sources) Choices() []menu.SourceEntry {
	listed := o.state.sources()
	entries := make([]menu.SourceEntry, 0, len(listed))

	for i := range listed {
		src := &listed[i]

		entries = append(entries, sourcecard.MenuEntry(&sourcelist.Choice{
			Key: src.Key, Name: src.Name, Host: "", Count: src.Count, Status: src.Status, Counted: src.Counted,
		}))
	}

	return entries
}

// Choose lists the source with key.
//
// Parameters:
//   - key: the source.
//
// Returns:
//   - tea.Cmd: the commands for its first pages, or nil when the view lists it already.
func (o sources) Choose(key string) tea.Cmd {
	return o.state.Choose(key)
}

// Listed returns the key of the source the view lists.
//
// Returns:
//   - string: the key, or "" before the view first opens.
func (o sources) Listed() string {
	return o.state.key
}

// Step lists the source by places after the one listed, or before it for a negative by.
//
// The places count in the order of the source menu, wrapping around at either end.
//
// Parameters:
//   - by: the places.
//
// Returns:
//   - tea.Cmd: the commands for the source's first pages, or nil when the view lists one source
//     or none.
func (o sources) Step(by int) tea.Cmd {
	state := o.state
	listed := state.sources()
	count := len(listed)

	if count <= 1 {
		return nil
	}

	at := max(slices.IndexFunc(listed, func(src listedSource) bool { return src.Key == state.key }), 0)

	return state.Choose(listed[(at+by+count)%count].Key)
}

// bump starts a new generation and cancels the requests of the current one.
func (s *State) bump() {
	s.cancel()

	//nolint:fatcontext // Every generation derives from the parent, never from the one before it.
	s.ctx, s.cancel = context.WithCancel(s.rt.Ctx)
	s.gen++
}

// generation returns the current generation, for the requests made for the view's source.
//
// Returns:
//   - [context.Context]: bounds the generation's requests. It ends at the next bump.
//   - uint64: the generation, which each answer includes so that stale ones can be dropped.
func (s *State) generation() (context.Context, uint64) {
	return s.ctx, s.gen
}

// name names the source the view lists and readies the row that creates a playlist, which ends
// the list of gofi's own playlists and of a source whose playlists gofi changes.
//
// Parameters:
//   - src: the source.
func (s *State) name(src *listedSource) {
	s.key, s.source, s.editor = src.Key, src.Name, src.Editor
	s.creates = src.Key == source.PlaylistsKey || src.Editor != nil

	trail := 0
	if s.creates {
		trail = 1
	}

	s.playlists.Trail(trail)
}

// noted sets the status of a source from the outcome of a call the view made for it. Since the
// call runs under the view's own generation, the status is reported under the lineup's current
// generation.
//
// Parameters:
//   - key: the key of the source.
//   - err: the call's error, or nil.
func (s *State) noted(key string, err error) {
	_, gen := s.rt.Lineup.Generation()

	s.rt.Lineup.Report(gen, key, err)
}

// show lists another source from its first playlist. It records the source's key and name and
// empties the listing, the cursor and the scroll position. It closes the detail and starts a new
// generation.
// gofi's own playlists end with the row that creates one.
//
// Parameters:
//   - src: the source.
func (s *State) show(src *listedSource) {
	s.name(src)

	s.detail = nil
	s.grid.Rewind()
	s.bump()
	s.playlists.Reset(src.Key, s.gen, s.pagerOf(src), src.Paging)
}

// sourceOf returns the source the view lists under key, as the sources read now give it.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - Source: the source.
//   - bool: false when no source the view lists has key.
func (s *State) sourceOf(key string) (listedSource, bool) {
	for _, src := range s.sources() {
		if src.Key == key {
			return src, true
		}
	}

	return listedSource{
		Lists: nil, Editor: nil, Warm: nil, Refresh: nil, Sorts: nil, Key: "", Name: "", Count: 0, Status: 0,
		Counted: false, Paging: catalog.Paging{Rows: 0, Local: false},
	}, false
}
