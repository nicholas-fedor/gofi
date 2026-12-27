// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cover

import (
	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tabs"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Toasts is the stack of toasts as the cover uses it, where esc dismisses them, and the log key
// shows the entry of the newest failure they report.
type Toasts interface {
	// Key dismisses the toasts on esc while any show, and reports whether it took the key.
	Key(key string) bool
	// TakeFailure takes the newest toast that reports a failure off the stack and returns the
	// failure's text, or "" while no toast reports one.
	TakeFailure() string
}

// MenuReporter reports whether a menu that can show over any view is open. Those are the Add to
// playlist menu and the context menu.
type MenuReporter interface {
	// Showing reports whether the menu is open.
	Showing() bool
}

// Deps is what a [Cover] shows and reaches outside itself through.
type Deps struct {
	// Log receives the failures of the rescan the Settings view requests.
	Log *zerolog.Logger
	// Run turns work into a command that runs outside the update loop.
	Run ask.Run
	// Tabs are the tabs of the main panel, whose open tab the cover shows in place of.
	Tabs *tabs.Tabs
	// Search is the Search view.
	Search view.Search
	// NowPlaying is the Now playing view.
	NowPlaying view.NowPlaying
	// NewSettings builds the Settings view over the settings, the themes, and the terminal's
	// appearance as they are when it opens.
	NewSettings func() view.Settings
	// SettingsNoted takes a message the Settings view reads or writes, logging its failure to log,
	// and reports whether it was one.
	SettingsNoted func(msg tea.Msg, log *zerolog.Logger) bool
	// Scanner scans the music folders for the Settings view's Rescan now, or is nil to scan
	// nothing.
	Scanner view.Scanner
	// Toasts is the stack of toasts, which esc dismisses before a view takes it.
	Toasts Toasts
	// AddTo is the Add to playlist menu.
	AddTo MenuReporter
	// Context is the context menu a right click opens.
	Context MenuReporter
	// Beneath reports whether the first run's dialog shows in the open tab's place.
	Beneath func() bool
	// ListedKey returns the key of the source the open view lists, or "" for none.
	ListedKey func() string
	// Favorite marks or unmarks the row under the cursor, or what plays.
	Favorite func() tea.Cmd
	// OpenAddTo opens the Add to playlist menu for the row under the cursor, or what plays.
	OpenAddTo func() tea.Cmd
	// Key handles a global or playback key.
	Key func(key string) tea.Cmd
}

// Cover is what shows in the open tab's place. That is the Search, the Now playing, and the
// Settings views, and the first run's empty panel.
type Cover struct {
	// search is the Search view. It keeps its query and results while an artist opened from them
	// shows, so esc can go back to them.
	search view.Search
	// nowPlaying is the Now playing view, which shows the current track while it is open.
	nowPlaying view.NowPlaying
	// settings is the Settings view, or nil while it is closed.
	settings view.Settings
	// scanner scans the music folders, or is nil.
	scanner view.Scanner
	// toasts is the stack of toasts.
	toasts Toasts
	// addTo is the Add to playlist menu.
	addTo MenuReporter
	// context is the context menu a right click opens.
	context MenuReporter
	// log receives the failures of the rescan.
	log *zerolog.Logger
	// run turns work into a command that runs outside the update loop.
	run ask.Run
	// tabs are the tabs of the main panel.
	tabs *tabs.Tabs
	// newSettings builds the Settings view as it opens.
	newSettings func() view.Settings
	// settingsNoted takes a message the Settings view reads or writes, logging its failure.
	settingsNoted func(msg tea.Msg, log *zerolog.Logger) bool
	// beneath reports whether the first run's dialog shows.
	beneath func() bool
	// listedKey returns the key of the source the open view lists.
	listedKey func() string
	// favorite marks or unmarks the row under the cursor.
	favorite func() tea.Cmd
	// openAddTo opens the Add to playlist menu.
	openAddTo func() tea.Cmd
	// key handles a global or playback key.
	key func(key string) tea.Cmd
}

// New returns the cover with the Search and Now playing views hidden and the Settings view closed.
//
// Parameters:
//   - deps: the views, the tabs, and what the cover reaches outside itself through.
//
// Returns:
//   - *Cover: the cover.
func New(deps *Deps) *Cover {
	return &Cover{
		search: deps.Search, nowPlaying: deps.NowPlaying, settings: nil, scanner: deps.Scanner, toasts: deps.Toasts,
		addTo: deps.AddTo, context: deps.Context, log: deps.Log, run: deps.Run, tabs: deps.Tabs,
		newSettings: deps.NewSettings, settingsNoted: deps.SettingsNoted, beneath: deps.Beneath,
		listedKey: deps.ListedKey, favorite: deps.Favorite, openAddTo: deps.OpenAddTo,
		key: deps.Key,
	}
}

// CloseCovers closes the Now playing and Settings views, as a layout without a main panel does,
// putting back a theme preview that was not kept.
func (c *Cover) CloseCovers() {
	c.nowPlaying.Close()
	c.CloseSettings()
}

// CountKind returns what the sidebar counts for each source while the main panel shows.
//
// The sidebar counts what the open tab counts, or albums while a view shows in its place, such as
// Search, Now playing, and Settings.
//
// Returns:
//   - sourcelist.CountKind: what to count.
func (c *Cover) CountKind() sourcelist.CountKind {
	if c.TabHidden() {
		return sourcelist.CountAlbums
	}

	return c.tabs.CountKind()
}

// Draw draws the view that shows in place of the open tab. That is the empty Library panel the
// first run's Welcome dialog shows over, or the Search, the Now playing, or the Settings view.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - frame: what the view's draw takes beside its own state.
//   - pal: the styles to draw with.
func (c *Cover) Draw(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	if part := c.ShownPart(); part != nil {
		part.Draw(cv, area, frame, pal)

		return
	}

	style.DrawPanel(cv, area, &style.Panel{
		Title: caption.LibraryLabel, Count: "",
		Picked: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: nil,
		CountCells: 0, Dashes: 0, Focused: false,
	}, pal)
}

// Help returns the group of keys of the view the main panel shows, for a view with keys of its own
// that the help names, such as SOURCES on the Sources view.
//
// The first run's dialog does not hide the open tab's group.
//
// Returns:
//   - []keymap.Group: the group, or none.
func (c *Cover) Help() []keymap.Group {
	shown := c.ShownPart()
	if shown == nil {
		shown = c.tabs.Spec(c.tabs.Current()).View
	}

	if shown == nil {
		return nil
	}

	group := shown.Help()
	if len(group.Entries) == 0 {
		return nil
	}

	return []keymap.Group{group}
}

// Menu returns the open tab's view while it shows a menu and no view shows in the tab's place.
//
// Returns:
//   - view.View: the view, or nil when no view shows a menu.
func (c *Cover) Menu() view.View { //nolint:ireturn // The views are of many types, held as View.
	if c.TabHidden() {
		return nil
	}

	return c.tabs.Menu()
}

// MenuOpen reports whether a menu is open, which takes every key press while it shows.
//
// That is a menu of the open tab's view, such as the add source menu, the Add to playlist menu, or
// the context menu, of which no two show together.
//
// Returns:
//   - bool: whether a menu is open.
func (c *Cover) MenuOpen() bool {
	return c.Menu() != nil || c.addTo.Showing() || c.context.Showing()
}

// NowPlaying returns the Now playing view.
//
// Returns:
//   - view.NowPlaying: the view.
func (c *Cover) NowPlaying() view.NowPlaying { //nolint:ireturn // The cover holds the view as its contract.
	return c.nowPlaying
}

// OpenNowPlaying opens the Now playing view in place of the open view, the search, or the Settings
// view.
//
// Returns:
//   - tea.Cmd: the command the view starts, such as the fetch of the lyrics, or nil.
func (c *Cover) OpenNowPlaying() tea.Cmd {
	c.LeaveSearch()
	c.CloseSettings()

	return c.nowPlaying.Show()
}

// Search returns the Search view.
//
// Returns:
//   - view.Search: the view.
func (c *Cover) Search() view.Search { //nolint:ireturn // The cover holds the view as its contract.
	return c.search
}

// Settings returns the Settings view while it is open.
//
// Returns:
//   - view.Settings: the view, or nil while it is closed.
func (c *Cover) Settings() view.Settings { //nolint:ireturn // The cover holds the view as its contract.
	return c.settings
}

// ShownPart returns the view the main panel shows.
//
// That is the Search, the Now playing, or the Settings view while it shows in the open tab's place,
// or else the open tab's view, or none for the first run.
//
// Returns:
//   - view.View: the view, or nil while the first run shows.
func (c *Cover) ShownPart() view.View { //nolint:ireturn // The views are of many types, held as View.
	switch {
	case c.beneath():
		return nil
	case c.search.Showing():
		return c.search
	case c.nowPlaying.Showing():
		return c.nowPlaying
	case c.settings != nil:
		return c.settings
	default:
		return c.tabs.Spec(c.tabs.Current()).View
	}
}

// TabHidden reports whether the Search, the Now playing, or the Settings view or the first run
// shows in place of the open tab.
//
// The tab strip and the sidebar then select no tab, and the keys the TUI handles skip the hidden
// tab's view.
//
// Returns:
//   - bool: whether the open tab is hidden.
func (c *Cover) TabHidden() bool {
	return c.search.Showing() || c.nowPlaying.Showing() || c.settings != nil || c.beneath()
}

// ToggleNowPlaying opens the Now playing view as [Cover.OpenNowPlaying] does, or closes it while it
// shows.
//
// Returns:
//   - tea.Cmd: the command the view starts as it opens, or nil.
func (c *Cover) ToggleNowPlaying() tea.Cmd {
	if c.nowPlaying.Showing() {
		c.nowPlaying.Close()

		return nil
	}

	return c.OpenNowPlaying()
}

// Views returns the views that show in the open tab's place, which the TUI runs after the tabs'
// own. Those are the Now playing and the Search views, and the Settings view while it is open.
//
// Returns:
//   - []view.View: the views.
func (c *Cover) Views() []view.View {
	views := []view.View{c.nowPlaying, c.search}

	if c.settings != nil {
		views = append(views, c.settings)
	}

	return views
}
