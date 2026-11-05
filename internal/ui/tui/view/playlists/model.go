// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/grid"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
)

// Source is a source the Playlists view lists: its key, its display name and its playlists.
type Source struct {
	// Lists lists the source's playlists and their tracks.
	Lists source.PlaylistBrowser
	// Warm knows which of the source's tracks cannot play, or is nil for a source that never
	// finds out ahead of playing.
	Warm source.Warmer
	// Key is the source's key, such as "gofi" or "youtube:4".
	Key string
	// Name is the source's display name, such as "Navidrome".
	Name string
}

// Lineup is the part of the lineup the Playlists view reports to. It holds the generation the
// source set's calls run under and the status the outcome of a call gives a source. It also holds
// a source's count of playlists and the refresh of what a source keeps.
type Lineup interface {
	view.CountingLineup

	// Refresh drops what the browser of the source with key keeps, so its listings are asked
	// for again.
	Refresh(key string)
}

// Controls is the part of the playback controller the Playlists view's keys and buttons drive.
type Controls interface {
	// Play replaces the queue with items and plays the one at start.
	Play(ctx context.Context, items []playback.Item, start int) error
	// Add appends items to the queue.
	Add(ctx context.Context, items []playback.Item) error
	// SetShuffle turns shuffle on or off.
	SetShuffle(ctx context.Context, on bool) error
}

// Library is gofi's own playlists, as the Playlists view, its detail and the Add to playlist menu
// read and change them.
type Library interface {
	// List returns every playlist, by name without case.
	List(ctx context.Context) ([]playlists.Playlist, error)
	// Entries returns one page of a playlist's entries, each with whether it can still play.
	Entries(ctx context.Context, id int64, query media.ListQuery) (media.Page[playlists.Entry], error)
	// Items returns the queue items that play the entries of a playlist that can still play.
	Items(ctx context.Context, id int64) ([]playback.Item, int, error)
	// Add appends items to a playlist.
	Add(ctx context.Context, name string, items []playback.Item) (playlists.Added, error)
	// Remove removes the entries at positions from a playlist.
	Remove(ctx context.Context, name string, positions []int) (playlists.Playlist, error)
	// Move moves the entry at from to to in a playlist.
	Move(ctx context.Context, name string, from, to int) (playlists.Playlist, error)
	// Delete deletes a playlist, by its ID and the count of entries its question showed.
	Delete(ctx context.Context, id int64, count int) (playlists.Playlist, error)
}

// Deps is what the Playlists view lists from and drives outside itself.
type Deps struct {
	// Parent is the context every generation's context derives from, such as the TUI's root
	// context.
	Parent context.Context //nolint:containedctx // Every generation derives from the TUI's own lifetime.
	// Lineup takes the outcome of the view's calls and refreshes its sources.
	Lineup Lineup
	// Ctrl receives the play and add commands.
	Ctrl Controls
	// Library is gofi's own playlists, whose keys edit them, or nil while gofi keeps none.
	Library Library
	// Builtins lists the rows of gofi's built-in lists, Favorites and Recently played, which
	// gofi's own playlists list first. It is nil while gofi keeps no playlists.
	Builtins Builtins
	// Sources returns the sources the view lists, in its source menu's order.
	Sources func() []Source
	// Call turns a controller call into a command that runs outside the update loop and reports
	// its failure.
	Call func(fn func(ctx context.Context) error) tea.Cmd
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Load turns a load of a playlist's tracks for a key into a command that runs outside the
	// update loop: items loads them as queue items, and act hands them to the controller. The
	// command reports how both went for the source with key in the lineup's generation gen. It names
	// the playlist when its tracks do not load.
	Load func(
		key string, gen uint64, items func(ctx context.Context) ([]playback.Item, error),
		act func(ctx context.Context, items []playback.Item) error,
	) tea.Cmd
	// Gone reports how much of a track its source lets gofi play, or is nil.
	Gone func(key, ref string) media.Availability
	// Now reads the clock, which the Recently played detail's Played column counts from.
	Now func() time.Time
	// SourceName names a source as the sidebar lists it, for the rows of gofi's own lists.
	SourceName func(key string) string
	// Log receives the failures to load a page or a playlist.
	Log *zerolog.Logger
}

// State is the state of the Playlists view. It holds the source it lists, which it chooses apart
// from the active source of the Albums, Artists and Tracks views. It holds its listing of that
// source's playlists and the playlist detail that opens from it. Its requests run under a
// generation of their own, so switching the active source never cancels them. Choosing another
// playlist source or refreshing it cancels the requests before it.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// deps is what the view lists from and drives.
	deps Deps
	// ctx bounds the requests of the current generation.
	ctx context.Context //nolint:containedctx // A generation's requests stop together when the next one starts.
	// cancel ends ctx.
	cancel context.CancelFunc
	// playlists lists the source's playlists, which its rows hold as albums, under the view's
	// own generation.
	playlists *list.List[media.Album]
	// detail is the playlist detail, which shows in place of the listing while it is open, or nil
	// while the listing shows.
	detail *openPlaylist
	// key is the key of the source the view lists, or "" until the view first opens.
	key string
	// source is the display name of the source the view lists, such as "Navidrome".
	source string
	// grid is the cover grid, which shows in place of the list while it is on.
	grid grid.State
	// gen counts the generations, starting at 1.
	gen uint64
	// height is the height of the main panel, including its border, which the detail fits.
	height int
	// creates reports whether the list ends with a row that creates a playlist, as the list of
	// gofi's own playlists does once it has loaded.
	creates bool
}

// New returns the Playlists view with no source chosen yet and its first generation started.
//
// Parameters:
//   - deps: the context the generations derive from, the lineup the view reports to, the
//     controller its keys drive, gofi's own playlists, the sources it lists, how its calls and
//     loads run, which tracks cannot play, the clock, the sources' names, and where the failures
//     to load go.
//
// Returns:
//   - *State: the view.
func New(deps Deps) *State {
	ctx, cancel := context.WithCancel(deps.Parent)

	return &State{
		deps: deps, ctx: ctx, cancel: cancel, key: "", gen: 1, detail: nil,
		playlists: list.New(func(page list.PageMsg[media.Album]) tea.Msg { return pageMsg{PageMsg: page} }),
		source:    "", grid: grid.New(), height: 0, creates: false,
	}
}

// bump starts a new generation and cancels the requests of the current one.
func (s *State) bump() {
	s.cancel()

	//nolint:fatcontext // Every generation derives from the parent, never from the one before it.
	s.ctx, s.cancel = context.WithCancel(s.deps.Parent)
	s.gen++
}

// generation returns the current generation, for the requests made for the view's source.
//
// Returns:
//   - [context.Context]: bounds the generation's requests. It ends at the next bump.
//   - uint64: the generation, which answers carry so stale ones can be dropped.
func (s *State) generation() (context.Context, uint64) {
	return s.ctx, s.gen
}

// name names the source the view lists and readies the row that creates a playlist, which ends
// the list of gofi's own playlists.
//
// Parameters:
//   - src: the source.
func (s *State) name(src *Source) {
	s.key, s.source, s.creates = src.Key, src.Name, src.Key == source.PlaylistsKey

	trail := 0
	if s.creates {
		trail = 1
	}

	s.playlists.Trail(trail)
}

// noted sets the status of a source from the outcome of a call the view made for it. The call
// runs under the view's own generation, so the status goes in under the lineup's current
// generation.
//
// Parameters:
//   - key: the key of the source.
//   - err: the call's error, or nil.
func (s *State) noted(key string, err error) {
	_, gen := s.deps.Lineup.Generation()

	s.deps.Lineup.Report(gen, key, err)
}

// show lists another source from its first playlist. It names the source and empties the
// listing, the cursor and the scroll position. It closes the detail and starts a new generation.
// gofi's own playlists end with the row that creates one.
//
// Parameters:
//   - src: the source.
func (s *State) show(src *Source) {
	s.name(src)

	s.detail = nil
	s.grid.Rewind()
	s.bump()
	s.playlists.Reset(src.Key, s.gen, playlistPager(src.Lists))
}

// sourceOf returns the source the view lists under key, as the sources read now give it.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - Source: the source.
//   - bool: false when no source the view lists has key.
func (s *State) sourceOf(key string) (Source, bool) {
	for _, src := range s.deps.Sources() {
		if src.Key == key {
			return src, true
		}
	}

	return Source{Lists: nil, Warm: nil, Key: "", Name: ""}, false
}
