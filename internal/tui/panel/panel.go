// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/marks"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/cover"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tabs"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Toasts is the stack of toasts as the main panel pushes and dismisses them.
type Toasts interface {
	cover.Toasts

	// Fail pushes an error toast for a failed call.
	Fail(err error, title string) tea.Cmd
}

// AddTo is the Add to playlist menu, which hangs under the row under the cursor.
type AddTo interface {
	cover.MenuReporter

	// Click does what a click on a zone of the menu does, and reports whether the zone was one.
	Click(tag any) (tea.Cmd, bool)
	// Close closes the menu.
	Close()
	// Open opens the menu for the row under the cursor, or the rows the user picked.
	Open(rows []view.Row) tea.Cmd
	// Holds reports whether a zone is the menu's.
	Holds(tag any) bool
	// Hover puts the menu's cursor on the entry the pointer is over, where a zone is one.
	Hover(tag any)
	// Key acts on a key press while the menu is open.
	Key(key string) tea.Cmd
	// Land takes in the playlists the menu lists and the outcome of an add, and reports whether the
	// message was one of them.
	Land(msg tea.Msg) (tea.Cmd, bool)
	// Draw draws the menu over the main panel while it is open.
	Draw(cv *canvas.Canvas, panel *layout.Rect, pal *style.Palette)
}

// Hoverer is a view whose open menu follows the pointer, such as a view with a source and a sort
// menu.
type Hoverer interface {
	// Hover puts the cursor of the view's open menu on the entry the pointer is over, where a zone
	// is one.
	Hover(tag any)
}

// Warmer is a view whose cursor rests on an item the warms ready to start sooner, such as the Queue
// and Playlists views.
type Warmer interface {
	// Warms returns the item under the cursor, and the playlist whose detail the view shows with
	// its first entry.
	Warms() warm.Shown
}

// Lists is the Playlists view as the main panel lists a source on it.
type Lists interface {
	Warmer
	active.ListsView

	// Choose lists the source with key.
	Choose(key string) tea.Cmd
	// OpenBuiltin lists gofi's own playlists and opens the detail of the built-in list with ref.
	OpenBuiltin(ref string) tea.Cmd
	// BuiltinOpen returns the Ref of the built-in list whose detail shows, or "".
	BuiltinOpen() string
	// KeepsOwn reports whether the view lists gofi's own playlists among its sources.
	KeepsOwn() bool
}

// SourcesView is the Sources view as the main panel opens its add source menu, and as the TUI tells
// it what changes in the music folders and the settings.
type SourcesView interface {
	active.FoldersView

	// OpenMenu opens the add source menu, with the cursor on its first kind.
	OpenMenu()
	// Reread reads the details the cards show again.
	Reread() tea.Cmd
	// YouTubeLogin returns how a YouTube source signs in, and whether it keeps a Google sign-in.
	YouTubeLogin(key string) (youtubelogin.Login, bool)
}

// Favorites is gofi's favorites as the marks look them up and the favorite key changes them.
type Favorites interface {
	marks.Lookup
	marks.Library
}

// Deps is what a [Panel] shows and reaches outside itself through.
type Deps struct {
	// Log receives the failures the main panel logs.
	Log *zerolog.Logger
	// Run turns work into a command that runs outside the update loop.
	Run ask.Run
	// Now reads the clock, which the warms' dwells count from.
	Now func() time.Time
	// Search is the Search view.
	Search view.Search
	// NowPlaying is the Now playing view.
	NowPlaying view.NowPlaying
	// NewSettings builds the Settings view as it opens.
	NewSettings func() view.Settings
	// SettingsNoted takes a message the Settings view reads or writes, logging its failure to log,
	// and reports whether it was one.
	SettingsNoted func(msg tea.Msg, log *zerolog.Logger) bool
	// Scanner scans the music folders for the Settings view's Rescan now, or is nil.
	Scanner view.Scanner
	// Toasts is the stack of toasts.
	Toasts Toasts
	// AddTo is the Add to playlist menu.
	AddTo AddTo
	// Lists is the Playlists view.
	Lists Lists
	// Queue is the Queue view, whose cursor the warms follow.
	Queue Warmer
	// SourcesView opens its add source menu and hears what changes in the music folders and the
	// settings.
	SourcesView SourcesView
	// Favorites keeps the favorites, or is nil while gofi keeps none.
	Favorites Favorites
	// Stations finds and keeps the stations a station's favorite names, or is nil.
	Stations marks.Stations
	// Sources are the TUI's sources, with the active one.
	Sources *active.Sources
	// Kinds declares the label of each kind of source, the name shown for a source the sidebar does
	// not list, or is nil to declare none.
	Kinds accounts.Declarer
	// Follower holds the sources in the sidebar's order.
	Follower *sourcelist.Follower
	// Beneath reports whether the first run's dialog shows in the open tab's place.
	Beneath func() bool
	// Control returns the zone of a player control, which does what its key does.
	Control func(key string) any
	// Key handles a global or playback key.
	Key func(key string) tea.Cmd
	// Entries are the tabs, in the order of the strip and the sidebar.
	Entries []tabs.Entry
	// Open is the tab open first.
	Open view.TabNumber
}

// Panel is the main panel of the compact and full layouts. It has the tabs, what covers them, and
// the routing of the keys, clicks, and asks that reach the views.
//
// It also holds the marks of the favorites the views show, and follows what the cursor rests on to
// warm it.
type Panel struct {
	// tabs are the tabs and their views.
	tabs *tabs.Tabs
	// cover holds what shows in the open tab's place.
	cover *cover.Cover
	// addTo is the Add to playlist menu.
	addTo AddTo
	// context is the context menu a right click opens.
	context *menu.Context
	// contextPress does what a key does in the owner of the context menu.
	contextPress func(key string) (tea.Cmd, bool)
	// lists is the Playlists view.
	lists Lists
	// queue is the Queue view.
	queue Warmer
	// sourcesView opens its add source menu and hears what changes in the music folders and the
	// settings.
	sourcesView SourcesView
	// lookup answers which rows are favorites, or is nil while gofi keeps none.
	lookup marks.Lookup
	// toasts is the stack of toasts.
	toasts Toasts
	// favorites changes the favorites the favorite key and the views' unmark asks change.
	favorites *marks.Favorites
	// sources are the TUI's sources.
	sources *active.Sources
	// listed is every source as the sidebar lists it, with the one it marks.
	listed *active.Listed
	// follower holds the sources in the sidebar's order.
	follower *sourcelist.Follower
	// warm readies the item under the cursor.
	warm *warm.Warms
	// log receives the failures the main panel logs.
	log *zerolog.Logger
	// run turns work into a command that runs outside the update loop.
	run ask.Run
	// now reads the clock.
	now func() time.Time
	// control returns the zone of a player control.
	control func(key string) any
	// marks is which of the rows the views show are favorites, and whether the current item is.
	marks marks.Marks
}

// New returns the main panel with its first tab open. The tab's place shows no other view, and
// the marks are not looked up yet.
//
// Its warms ready the item under the cursor of the views it follows, under ctx.
//
// Parameters:
//   - ctx: the context the warms run under.
//   - deps: the views, the tabs, and what the main panel reaches outside itself through.
//
// Returns:
//   - *Panel: the panel.
func New(ctx context.Context, deps *Deps) *Panel {
	built := &Panel{
		tabs: nil, cover: nil, addTo: deps.AddTo, context: &menu.Context{}, contextPress: nil, lists: deps.Lists,
		queue: deps.Queue, sourcesView: deps.SourcesView, lookup: nil, toasts: deps.Toasts, favorites: nil,
		sources: deps.Sources, listed: nil, follower: deps.Follower, warm: warm.New(ctx, deps.Follower),
		log: deps.Log, run: deps.Run, now: deps.Now, control: deps.Control, marks: marks.New(),
	}

	// The list reads the open tab and what it counts as it lists the sources, once the tabs and the
	// cover below exist.
	built.listed = active.NewListed(deps.Sources, deps.Lists, deps.Kinds,
		func() view.TabNumber { return built.tabs.Current() },
		func() sourcelist.CountKind { return built.cover.CountKind() })

	// A missing library or editor must reach the marks as none at all.
	var (
		lib  marks.Library
		kept marks.Stations
	)

	if deps.Favorites != nil {
		built.lookup, lib = deps.Favorites, deps.Favorites
	}

	if deps.Stations != nil {
		kept = deps.Stations
	}

	built.favorites = marks.NewFavorites(lib, kept, &built.marks, built.run)
	built.tabs = tabs.New(&tabs.Deps{
		Entries: deps.Entries, Open: deps.Open, Covers: func() []view.View { return built.cover.Views() },
	})
	built.cover = cover.New(&cover.Deps{
		Log: deps.Log, Run: deps.Run, Tabs: built.tabs, Search: deps.Search, NowPlaying: deps.NowPlaying,
		NewSettings: deps.NewSettings, SettingsNoted: deps.SettingsNoted, Scanner: deps.Scanner,
		Toasts: deps.Toasts, AddTo: deps.AddTo, Context: built.context, Beneath: deps.Beneath,
		ListedKey: built.listed.ListedKey,
		Favorite:  built.toggleFavorite, OpenAddTo: built.openAddTo, Key: deps.Key,
	})

	return built
}

// AddTo returns the Add to playlist menu.
//
// Returns:
//   - AddTo: the menu.
func (p *Panel) AddTo() AddTo { //nolint:ireturn // The panel holds the menu as its contract.
	return p.addTo
}

// Cover returns what shows in the open tab's place.
//
// Returns:
//   - *cover.Cover: the cover.
func (p *Panel) Cover() *cover.Cover {
	return p.cover
}

// Draw draws the main panel of the compact and full layouts.
//
// While the Search view, the Now playing view, or the Settings view shows in place of the open tab,
// it draws that view. Otherwise it draws the open view's panel, with the add source menu over the
// Sources panel while it is open.
//
// The Add to playlist menu and the context menu show over the view while they are open. The context
// menu stays within the panel's border.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing album.
//   - covers: the album covers the art tiles draw, or nil to draw only placeholders.
//   - pal: the styles to draw with.
func (p *Panel) Draw(
	cv *canvas.Canvas, area *layout.Rect, st *playback.State, covers *artwork.Artwork, pal *style.Palette,
) {
	if p.addTo.Showing() {
		defer p.addTo.Draw(cv, area, pal)
	}

	if p.context.Showing() {
		inside := layout.Rect{
			Col: area.Col + 1, Row: area.Row + 1, Width: area.Width - style.BorderCells,
			Height: area.Height - style.BorderCells,
		}

		defer p.context.Draw(cv, &inside, pal)
	}

	if p.cover.TabHidden() {
		p.cover.Draw(cv, area, p.frame(st, covers), pal)

		return
	}

	p.tabs.Draw(cv, area, p.frame(st, covers), pal)
}

// Favorites returns the favorites the favorite key and the views' unmark asks change.
//
// Returns:
//   - *marks.Favorites: the favorites.
func (p *Panel) Favorites() *marks.Favorites {
	return p.favorites
}

// Listed returns every source as the sidebar lists it, with the one it marks.
//
// Returns:
//   - *active.Listed: the list.
func (p *Panel) Listed() *active.Listed {
	return p.listed
}

// Marks returns which of the rows the views show are favorites, and whether the current item is.
//
// Returns:
//   - *marks.Marks: the marks.
func (p *Panel) Marks() *marks.Marks {
	return &p.marks
}

// PlaylistsView returns the Playlists view.
//
// Returns:
//   - Lists: the view.
func (p *Panel) PlaylistsView() Lists { //nolint:ireturn // The panel holds the view as its contract.
	return p.lists
}

// SourcesView returns the Sources view.
//
// Returns:
//   - SourcesView: the view.
func (p *Panel) SourcesView() SourcesView { //nolint:ireturn // The panel holds the view as its contract.
	return p.sourcesView
}

// Tabs returns the tabs and their views.
//
// Returns:
//   - *tabs.Tabs: the tabs.
func (p *Panel) Tabs() *tabs.Tabs {
	return p.tabs
}

// frame returns what the views' draws take beside their own state.
//
// The covers stay a *artwork.Artwork inside the frame, so a nil one still reads as covers that draw
// only placeholders.
//
// Parameters:
//   - st: the playback state.
//   - covers: the album covers, or nil.
//
// Returns:
//   - *view.Frame: the frame, whose player controls do what their keys do.
func (p *Panel) frame(st *playback.State, covers *artwork.Artwork) *view.Frame {
	return &view.Frame{Playback: st, Marks: &p.marks, Control: p.control, Covers: covers}
}
