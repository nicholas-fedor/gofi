// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/marks"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	searchview "github.com/nicholas-fedor/gofi/internal/tui/panel/search"
	settingsview "github.com/nicholas-fedor/gofi/internal/tui/panel/settings"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tablist"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tabs"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tracks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/frame"
	"github.com/nicholas-fedor/gofi/internal/tui/sidebar"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// boardParts is what a board's screen holds beside the playback state: the dialogs, the main
// panel, the covers, the Up next panel, the toasts, the scrobbler's report, the sidebar's cursor and
// the help overlay.
type boardParts struct {
	// dialogs holds the dialog open over the board, and the first run's Welcome dialog beneath the
	// others.
	dialogs *dialog.Host
	// panel is the main panel, or nil until [registered] hands the board's views to it.
	panel *panel.Panel
	// artwork holds the album covers the art tiles draw, or nil to draw only placeholders.
	artwork *artwork.Artwork
	// upNext is the Up next panel's scroll and cursor and the Mini player queue's cursor.
	upNext *upnext.Panel
	// toasts is the stack of notifications drawn over the main panel.
	toasts toast.Stack
	// scrobble holds the scrobbler's latest report.
	scrobble scrobble.Reports
	// sidebar is the sidebar's cursor, which shows while the sidebar has focus.
	sidebar sidebar.Cursor
	// help is the state of the help overlay.
	help help.State
}

// boardView is a board's TUI state with its main panel, and the panel of the full layout that has
// focus.
type boardView struct {
	boardParts

	// focus is the panel of the full layout that has focus.
	focus frame.Focus
}

// boardState is a board's TUI state as its helpers set it up, with the tab the board opens and the
// views it shows in that tab's place, which [registered] hands their owners.
type boardState struct {
	boardParts

	// search is the Search view the board shows, or nil for none.
	search *searchview.State
	// nowPlaying is the Now playing view the board shows, or nil for none.
	nowPlaying *nowplaying.State
	// settings is the Settings view the board shows, or nil while it is closed.
	settings *settingsview.State
	// marks is which of the rows the board shows are favorites.
	marks marks.Marks
	// views are the views the board shows, or nil for those it leaves out.
	views tablist.Views
	// lineup lists every source as the board's sidebar shows it, in display order, with its
	// status and its count.
	lineup []sourcelist.Choice
	// tab is the tab the board opens.
	tab panelview.TabNumber
	// active is the position in lineup of the source the sidebar marks, or -1 for gofi's own
	// playlists.
	active int
	// focus is the panel of the full layout that has focus.
	focus frame.Focus
	// width is the board's width.
	width int
	// height is the board's height.
	height int
}

// boardDialogMsg asks a board's dialog host for the dialog it carries.
type boardDialogMsg struct {
	// dialog is the dialog, or nil for none.
	dialog dialog.Dialog
}

// boardLists is the Playlists view as a board's sidebar reads it, listing the source the board
// marks.
type boardLists struct {
	// key is the key of the source the view lists, or "" for gofi's own playlists.
	key string
}

// boardDialogs returns the dialog host of a board, which opens the dialog each [boardDialogMsg]
// carries, and closes and repaints nothing else.
//
// Returns:
//   - *dialog.Host: the host.
func boardDialogs() *dialog.Host {
	open := func(_ *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
		asked, ok := msg.(boardDialogMsg)

		return asked.dialog, nil, ok
	}

	return dialog.NewHost(&dialog.HostDeps{
		Runtime: nil, Toasts: nil, CloseSettings: func() {}, Repaint: func() {},
		Specs: func() []dialog.Spec { return []dialog.Spec{{Open: open, Land: nil, Stray: nil}} },
	})
}

// showDialog opens a dialog over a board, as the host opens it for an ask in the full layout.
//
// The first run's Welcome dialog opens beneath the others, and any other dialog over the screen.
//
// Parameters:
//   - vw: the board's TUI state.
//   - shown: the dialog, or nil for none.
func showDialog(vw *boardState, shown dialog.Dialog) {
	vw.dialogs.Ask(boardDialogMsg{dialog: shown}, layout.FullMinWidth, layout.FullMinHeight)
}

// registered hands a board's views to the main panel that holds them, as the model does.
//
// The tab the board opens is open, the board's marks are the panel's, and the Settings view opens
// over the tab when the board shows it.
//
// Parameters:
//   - t: the test.
//   - b: the board's TUI state.
//
// Returns:
//   - boardView: the state with its main panel, whose sidebar lists the board's sources.
func registered(t *testing.T, b boardState) boardView {
	t.Helper()

	vw := b.boardParts

	dialogs := vw.dialogs
	sources, lists := listedSources(t, b.lineup, b.active)

	vw.panel = panel.New(t.Context(), &panel.Deps{
		Log: nil, Run: nil, Now: nil, Search: b.search, NowPlaying: b.nowPlaying,
		NewSettings: func() panelview.Settings { return b.settings }, SettingsNoted: nil, Scanner: nil,
		Toasts: &vw.toasts, AddTo: b.views.AddTo, Lists: lists, Queue: nil, SourcesView: nil, Favorites: nil, Stations: nil,
		Sources: sources, Kinds: nil, Follower: nil, Beneath: dialogs.BeneathOpen,
		Control: func(key string) any { return transport.ControlZone{Key: key} }, Key: nil,
		Entries: boardEntries(&b.views), Open: b.tab,
	})
	*vw.panel.Marks() = b.marks

	if b.settings != nil {
		vw.panel.Cover().OpenSettings(b.width, b.height)
	}

	vw.panel.Listed().ListSources()

	return boardView{boardParts: vw, focus: b.focus}
}

// regions returns the regions of a board's screen, with the board's panel in focus.
//
// Returns:
//   - *frame.Regions: the regions.
func (b *boardView) regions() *frame.Regions {
	regions := frame.New(&frame.Deps{
		Panel: b.panel, UpNext: b.upNext, Dialogs: b.dialogs, Toasts: &b.toasts, Art: b.artwork, Help: &b.help,
		Side: &b.sidebar, Follower: nil,
	})

	regions.SetFocus(b.focus)

	return regions
}

// SourceKey returns the key of the source the view lists.
func (b boardLists) SourceKey() string {
	return b.key
}

// Choose lists nothing, since a board chooses no source.
func (boardLists) Choose(string) tea.Cmd {
	return nil
}

// Warms returns no item, since a board warms none.
func (boardLists) Warms() warm.Shown {
	return warm.Shown{Row: warm.Target{}, Opened: warm.Target{}, First: warm.Target{}, Loaded: false}
}

// listedSources returns the sources a board's sidebar lists, as a follower holds them: each with
// the name, host and status its entry shows, and its count for every kind a view counts.
//
// The marked source is active, and the Playlists view lists it.
//
// Parameters:
//   - t: the test.
//   - lineup: the sources as the sidebar lists them.
//   - marked: the position in lineup of the marked source, or -1 for gofi's own playlists.
//
// Returns:
//   - *active.Sources: the sources.
//   - boardLists: the Playlists view.
func listedSources(t *testing.T, lineup []sourcelist.Choice, marked int) (*active.Sources, boardLists) {
	t.Helper()

	list := make([]source.Connection, 0, len(lineup))
	for _, each := range lineup {
		list = append(list, source.Connection{Key: each.Key, Name: each.Name, Host: each.Host, Status: each.Status})
	}

	follower := sourcelist.NewFollower(list)

	for _, each := range lineup {
		if !each.Counted {
			continue
		}

		for kind := range sourcelist.CountPlaylists + 1 {
			follower.Tallied(each.Key, kind, each.Count)
		}
	}

	sources, lists := active.NewSources(t.Context(), follower), boardLists{key: ""}

	if marked >= 0 {
		lists.key = lineup[marked].Key
		require.True(t, sources.Activate(lists.key), "the board lists the source it marks")
	}

	return sources, lists
}

// listedOf returns a board's sources as its sidebar lists them, which name the sources the
// board's views show.
//
// Parameters:
//   - t: the test.
//   - lineup: the sources as the sidebar lists them.
//   - kinds: declares the label of each kind of source.
//
// Returns:
//   - *active.Listed: the list.
func listedOf(t *testing.T, lineup []sourcelist.Choice, kinds accounts.Declarer) *active.Listed {
	t.Helper()

	sources, lists := listedSources(t, lineup, -1)
	listed := active.NewListed(sources, lists, kinds,
		func() panelview.TabNumber { return panelview.TabAlbums },
		func() sourcelist.CountKind { return sourcelist.CountAlbums })

	listed.ListSources()

	return listed
}

// boardEntries returns the tabs of a board in strip order, each with the view the board holds
// for it, or with none.
//
// Parameters:
//   - vw: the board's TUI state.
//
// Returns:
//   - []tabs.Entry: the tabs.
func boardEntries(vw *tablist.Views) []tabs.Entry {
	entries := []tabs.Entry{
		{Tab: artists.Tab(), View: nil},
		{Tab: albumsview.Tab(), View: nil},
		{Tab: tracks.Tab(), View: nil},
		{Tab: playlistsview.Tab(), View: nil},
		{Tab: queue.Tab(), View: nil},
		{Tab: radio.Tab(), View: nil},
		{Tab: sourcesview.Tab(), View: nil},
	}

	// A view the board leaves nil leaves its tab with none, rather than with a nil view.
	held := []panelview.View{nil, nil, nil, nil, nil, nil, nil}

	if vw.Artists != nil {
		held[0] = vw.Artists
	}

	if vw.Albums != nil {
		held[1] = vw.Albums
	}

	if vw.Tracks != nil {
		held[2] = vw.Tracks
	}

	if vw.Lists != nil {
		held[3] = vw.Lists
	}

	if vw.Queue != nil {
		held[4] = vw.Queue
	}

	if vw.Radio != nil {
		held[5] = vw.Radio
	}

	if vw.Sources != nil {
		held[6] = vw.Sources
	}

	for i := range entries {
		entries[i].View = held[i]
	}

	return entries
}

// tabView returns the view a tab of a TUI state holds, as the type the test built it.
//
// Parameters:
//   - t: the test.
//   - vw: the TUI state.
//   - tab: the tab.
//
// Returns:
//   - T: the view.
func tabView[T panelview.View](t *testing.T, vw *boardParts, tab panelview.TabNumber) T {
	t.Helper()

	held, ok := vw.panel.Tabs().Spec(tab).View.(T)
	require.True(t, ok, "the tab holds the view")

	return held
}
