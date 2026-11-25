// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/marks"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto"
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
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// boardView is a board's TUI state with its main panel, and the panel of the full layout that has
// focus.
type boardView struct {
	view

	// focus is the panel of the full layout that has focus.
	focus frame.Focus
}

// boardState is a board's TUI state as its helpers set it up, with the tab the board opens and the
// views it shows in that tab's place, which [registered] hands their owners.
type boardState struct {
	view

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

// designView returns the TUI state each design board shows, chosen by its file name. Every board
// lists the sources of the source menu boards, with the local files active and their album orders
// offered. Every board offers Favorites only in its sort menu.
//
// The boards it sets up itself show these:
//   - the Albums boards at 80x24 list the local files, with or without the source or sort menu
//     open. Others list one artist's local albums, or a Navidrome server in each loading and
//     failure state.
//   - the Albums boards of the full layout list the local files, with or without the source menu
//     open, or Navidrome's albums with the sort menu open. The added times count from
//     library.BoardNow.
//   - the Search boards show the search for "boards", of every source or of Navidrome alone.
//   - the Queue board shows its queue with the cursor on Black Milk.
//   - the Sources board shows the cards of its sources.
//   - the album detail board shows Mezzanine's tracks.
//   - the help overlay board shows the overlay over the Albums board.
//   - the grid board shows the Albums board's albums as cards, with Jellyfin offline.
//   - the Artists board shows Massive Attack's albums with Mezzanine in focus.
//   - the Tracks board shows the local files' tracks with the cursor on Reckoner.
//   - the Radio board lists its stations with NTS Radio 1 under the cursor.
//
// Other helpers set up the rest, one of these groups each:
//   - the add source menu, find and sidebar focus boards.
//   - the YouTube boards.
//   - the Navidrome Playlists board and the two-disc album board.
//   - the boards that mark favorites.
//   - the boards of gofi's own lists.
//   - the theme editor boards.
//   - the boards that edit sources and pick a browser.
//
// The other boards show no albums.
func designView(t *testing.T, file string) boardView {
	t.Helper()

	return registered(t, designBoard(t, file))
}

// designBoard returns the TUI state a design board shows, as [designView] describes it, before
// its tabs and the views in the open tab's place are handed their owners.
//
// Parameters:
//   - t: the test.
//   - file: the board's file, whose name chooses the board.
//
// Returns:
//   - boardState: the state.
func designBoard(t *testing.T, file string) boardState {
	t.Helper()

	board := strings.TrimSuffix(filepath.Base(file), ".txt")
	width, height := boardSize(board)

	vw := boardState{
		dialogs: boardDialogs(),
		views: tablist.Views{
			Lists: playlistsview.New(&panelview.Runtime{
				Ctx: t.Context(), Run: nil, Player: nil, Lineup: nil, Favorites: nil, Call: nil, Load: nil, State: nil,
				Gone: nil, Now: nil,
			}, playlistsview.Deps{Sources: boardPlaylistLineup(func() []playlistsview.Source { return nil })}),
			Queue: queue.New(&panelview.Runtime{Player: nil, Call: nil, State: nil, Gone: nil}),
			AddTo: addto.New(addto.Deps{
				Library: nil, Run: nil, Sources: nil, Toasts: nil, Log: nil, Changed: nil, Covered: nil,
			}),
			Artists: nil, Albums: nil, Tracks: nil, Radio: nil, Sources: nil, Search: nil, NowPlaying: nil,
		},
		now:    library.BoardNow,
		lineup: designMenu(),
		active: 0,
		upNext: upnext.New(table.NewQueueCursor(nil, nil, nil), nil, nil),
		search: nil, nowPlaying: nil, settings: nil, tab: panelview.TabAlbums, width: width, height: height,
	}
	src := source.Connection{
		Browser: &library.AlbumsBrowser{}, Key: source.LocalKey, Name: localName, Sorts: index.AlbumSorts(),
	}

	if strings.HasPrefix(board, "albums-80x24-") {
		src.Key, src.Name = designtest.ServerKey, boardServerName
	}

	vw.views.Albums = newBoardAlbums(t, &src, width, height)

	if sortMenuBoard(t, &vw, board) || featureBoard(t, &vw, board) || settingsSectionBoard(t, &vw, board) ||
		radioBoard(t, &vw, board) || youtubeBoard(t, &vw, board) || playlistsBoard(t, &vw, board) ||
		favoritesBoard(t, &vw, board) || ownBoard(t, &vw, board) || themeEditorBoard(t, &vw, board) ||
		editBoard(t, &vw, board) || soundcloudBoard(t, &vw, board) {
		return vw
	}

	switch board {
	case "albums-80x24-source-menu", "albums-120x36-source-menu", "albums-200x50-source-menu":
		// The boards highlight Moon Safari, the third album, and open the menu on Local.
		vw.views.Albums = localBoardAlbums(t, width, height)
		openMenu(t, vw.views.Albums, keymap.SourceMenu)
	case "albums-120x36-playing", "albums-200x50-playing", "help-overlay-120x36", "compact-albums-80x24":
		// The boards highlight Moon Safari, the third album.
		vw.views.Albums = localBoardAlbums(t, width, height)
		vw.help.Open = board == "help-overlay-120x36"
	case "albums-80x24-first-page-loading":
		vw.views.Albums.Load()
	case "albums-80x24-rows-loading":
		files := &library.AlbumsBrowser{Listing: library.RowsLoadingAlbums(), Total: library.RowsLoadingTotal}
		vw.views.Albums = boardAlbumsView(t, src.Key, src.Name, src.Sorts, files, width, height)
		// The board highlights Tomorrow’s Harvest, the third row shown, with the second page
		// still loading.
		clickAlbums(t, vw.views.Albums, albumsview.RowZone{Index: 106})
		clickAlbums(t, vw.views.Albums, albumsview.RowZone{Index: 96})
	case "albums-80x24-artist":
		files := &library.AlbumsBrowser{
			ByArtist: map[string][]catalog.Album{library.AlbumsArtist: library.ArtistAlbums()},
		}

		src.Browser, src.Key, src.Name = files, source.LocalKey, localName
		vw.views.Albums = newBoardAlbums(t, &src, width, height)
		vw.views.Albums.Filter(albumsview.Artist{Ref: library.AlbumsArtist, Name: library.AlbumsArtist})
		vw.views.Albums.Show()
		settleAlbums(t, vw.views.Albums, vw.views.Albums.Load())
		// The board highlights Geogaddi, the third album.
		settleAlbums(t, vw.views.Albums, clickAlbums(t, vw.views.Albums, albumsview.RowZone{Index: 2}))
	case "search-80x24":
		vw.search = compactSearchState(t, searchRows(layout.CompactMinHeight))
		// The board highlights the first album, one row below the artist, with the results in
		// focus.
		vw.search.Key(keymap.Down, "")
		vw.search.Key(keymap.Down, "")
	case "queue-120x36":
		st := designtest.QueueState()
		vw.tab = panelview.TabQueue
		vw.views.Queue = boardQueueState(t, &st, layout.PanelHeight(36))
		vw.marks = queueBoardMarks(&st)
	case "album-detail-120x36":
		vw.views.Albums = localBoardAlbums(t, width, height)
		vw.views.Albums = detailBoardState(t)
	case "albums-grid-120x36":
		// The board highlights Moon Safari, the third album.
		vw.views.Albums = localBoardAlbums(t, width, height)
		cmd, ok := vw.views.Albums.Key(keymap.ViewToggle, "")
		require.True(t, ok)
		settleAlbums(t, vw.views.Albums, cmd)

		vw.lineup[1].Status = source.StatusOffline
	case "notifications-errors-120x36":
		// The board shows its toasts over the Albums board, with Moon Safari highlighted.
		vw.views.Albums = localBoardAlbums(t, width, height)
		vw.toasts = boardToasts()
	case "settings-appearance-120x36", "flow-import-theme-120x36":
		vw.settings = boardSettings(t)
		showDialog(&vw, flowBoardDialog(t, board))
	case "search-120x36", "search-120x36-single-source":
		vw.search = wideSearchState(t, searchRows(36))
		if board == "search-120x36-single-source" {
			vw.search = scopedBoardState(t, searchRows(36))
		}

		// The boards highlight the first album, one row below the artist.
		vw.search.Key(keymap.Down, "")
		vw.search.Key(keymap.Down, "")

		if board == "search-120x36" {
			markSearchBoard(&vw)
		}
	case "artists-120x36":
		vw.tab = panelview.TabArtists
		vw.views.Artists, _, _ = artistsBoardState(t)
		vw.lineup = artistsLineup()
	case "artists-120x36-adding":
		vw.tab = panelview.TabArtists
		vw.views.Artists = artistsAddingBoardState(t)
		vw.lineup = artistsLineup()
	case "tracks-120x36":
		vw.tab = panelview.TabTracks
		vw.views.Tracks = boardTrackView(t)
		vw.lineup = tracksLineup()
	case "sources-120x36", "flow-add-navidrome-120x36", "flow-add-navidrome-120x36-api-key",
		"flow-link-plex-120x36", "flow-jellyfin-quick-connect-120x36", "flow-keyring-unavailable-120x36",
		"flow-add-youtube-120x36", "flow-add-youtube-120x36-google-code":
		boardSources(t).show(&vw)
		showDialog(&vw, flowBoardDialog(t, board))
	case "first-run-120x36":
		showDialog(&vw, welcomeBoard(t))
		vw.lineup = designMenu()[:1]
	case "radio-120x36":
		st := radiotest.ScreenPlayback()
		vw.tab = panelview.TabRadio
		vw.views.Radio = radioBoardView(t, &st)
	case "albums-80x24-load-failed":
		files := &library.AlbumsBrowser{Err: errWindowLoad, Total: catalog.TotalUnknown}
		vw.views.Albums = boardAlbumsView(t, src.Key, src.Name, src.Sorts, files, width, height)
	case "albums-80x24-page-failed":
		vw.views.Albums = pageFailedAlbums(t, &src, width, height)
	default:
		// The mini player and too small boards show no albums.
	}

	return vw
}

// boardDialogMsg asks a board's dialog host for the dialog it carries.
type boardDialogMsg struct {
	// dialog is the dialog, or nil for none.
	dialog dialog.Dialog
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

// boardToasts returns the stack the notifications board shows: the audio device error, the Plex
// warning and the scrobble info, oldest first.
//
// Returns:
//   - toast.Stack: the stack.
func boardToasts() toast.Stack {
	var stack toast.Stack

	stack.Push(ask.Error, "Audio device unavailable", "ALSA: device busy · run gofi doctor")
	stack.Push(ask.Warning, "Plex not linked", "Open Sources to sign in")
	stack.Push(ask.Info, "3 scrobbles queued", "Sent when Last.fm is reachable")

	return stack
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

	vw := b.view

	dialogs := vw.dialogs
	sources, lists := listedSources(t, b.lineup, b.active)

	vw.panel = panel.New(&panel.Deps{
		Log: nil, Run: nil, Now: nil, Search: b.search, NowPlaying: b.nowPlaying,
		NewSettings: func() panelview.Settings { return b.settings }, SettingsNoted: nil, Scanner: nil,
		Toasts: &vw.toasts, AddTo: b.views.AddTo, Lists: lists, Queue: nil, SourcesView: nil, Favorites: nil, Stations: nil,
		Sources: sources, Kinds: nil, Follower: nil, Warm: nil, Beneath: dialogs.BeneathOpen,
		Control: func(key string) any { return transport.ControlZone{Key: key} }, Key: nil,
		Entries: boardEntries(&b.views), Open: b.tab,
	})
	*vw.panel.Marks() = b.marks

	if b.settings != nil {
		vw.panel.Cover().OpenSettings(b.width, b.height)
	}

	vw.panel.Listed().ListSources()

	return boardView{view: vw, focus: b.focus}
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

// boardLists is the Playlists view as a board's sidebar reads it, listing the source the board
// marks.
type boardLists struct {
	// key is the key of the source the view lists, or "" for gofi's own playlists.
	key string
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

// viewsOf returns the views of a model's main panel, as tablist built them.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//
// Returns:
//   - tablist.Views: the views.
func viewsOf(t *testing.T, m *Model) tablist.Views {
	t.Helper()

	tabs := m.view.panel.Tabs()

	// tabView returns the view of a tab.
	tabView := func(tab panelview.TabNumber) panelview.View {
		return tabs.Spec(tab).View
	}

	views := tablist.Views{
		Artists: nil, Albums: nil, Tracks: nil, Lists: nil, Queue: nil, Radio: nil, Sources: nil, Search: nil,
		NowPlaying: nil, AddTo: nil,
	}

	var ok [10]bool

	views.Artists, ok[0] = tabView(panelview.TabArtists).(*artists.State)
	views.Albums, ok[1] = tabView(panelview.TabAlbums).(*albumsview.State)
	views.Tracks, ok[2] = tabView(panelview.TabTracks).(*tracks.State)
	views.Lists, ok[3] = tabView(panelview.TabPlaylists).(*playlistsview.State)
	views.Queue, ok[4] = tabView(panelview.TabQueue).(*queue.State)
	views.Radio, ok[5] = tabView(panelview.TabRadio).(*radio.State)
	views.Sources, ok[6] = tabView(panelview.TabSources).(*sourcesview.State)
	views.Search, ok[7] = m.view.panel.Cover().Search().(*searchview.State)
	views.NowPlaying, ok[8] = m.view.panel.Cover().NowPlaying().(*nowplaying.State)
	views.AddTo, ok[9] = m.view.panel.AddTo().(*addto.Menu)

	require.Equal(t, [10]bool{true, true, true, true, true, true, true, true, true, true}, ok)

	return views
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
func tabView[T panelview.View](t *testing.T, vw *view, tab panelview.TabNumber) T {
	t.Helper()

	held, ok := vw.panel.Tabs().Spec(tab).View.(T)
	require.True(t, ok, "the tab holds the view")

	return held
}

// retab hands a model a main panel over views, with the same tab open and the same marks, for a
// test that swapped one of its views.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - views: the views.
func retab(t *testing.T, m *Model, views *tablist.Views) {
	t.Helper()

	marks, open := *m.view.panel.Marks(), m.view.panel.Tabs().Current()

	m.view.panel = m.newPanel(views, warm.New(t.Context(), m.follower))
	*m.view.panel.Marks() = marks
	m.view.panel.Tabs().Select(open)

	// The mouse clicks the new panel's views, and the regions show them with the same panel in
	// focus.
	focus := m.regions.Focus()

	m.mouse = m.newMouse()
	m.regions = m.newRegions()
	m.regions.SetFocus(focus)
}

// openMenu opens a menu of a part's pickers with its key, as a board shows it open.
//
// Parameters:
//   - t: the test.
//   - part: the part.
//   - key: the menu's key, such as ctrl+s for the source menu.
func openMenu(t *testing.T, part panelview.View, key string) {
	t.Helper()

	_, ok := part.Key(key, "")
	require.True(t, ok)
	require.True(t, part.Menu())
}

// sortMenuBoard sets up the TUI state of the sort menu boards, which open the menu on recently
// added with Moon Safari, the third album, highlighted. The 80x24 board lists the local files' four
// orders. The 120x36 board lists Navidrome's albums and its six orders, so its count reads
// Navidrome's. The playing album plays from the local files, so it shows no marker there.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is a sort menu board.
func sortMenuBoard(t *testing.T, vw *boardState, board string) bool {
	t.Helper()

	switch board {
	case "albums-80x24-sort-menu":
		vw.views.Albums = localBoardAlbums(t, layout.CompactMinWidth, layout.CompactMinHeight)
	case "albums-120x36-sort-menu":
		albums := library.BoardAlbums()
		for i := range albums {
			albums[i].Source = designtest.ServerKey
		}

		files := &library.AlbumsBrowser{Listing: albums, Total: menuServerCount}
		vw.views.Albums = boardAlbumsView(t, designtest.ServerKey, boardServerName, catalog.AlbumSorts(), files, 120, 36)
		vw.active = 2

		settleAlbums(t, vw.views.Albums, clickAlbums(t, vw.views.Albums, albumsview.RowZone{Index: library.AlbumsCursor}))
	default:
		return false
	}

	openMenu(t, vw.views.Albums, keymap.SortMenu)

	return true
}

// designMenu returns the sources the source menu boards list: the local files and Navidrome
// connected with the counts the boards show, Navidrome at its host, Jellyfin not checked yet,
// and Plex waiting to be signed in to.
func designMenu() []sourcelist.Choice {
	return []sourcelist.Choice{
		{Key: source.LocalKey, Name: localName, Count: menuLocalCount, Status: source.StatusConnected, Counted: true},
		{Key: "jellyfin:1", Name: "Jellyfin", Count: 0, Status: source.StatusUnchecked, Counted: false},
		{
			Key: designtest.ServerKey, Name: boardServerName, Host: boardServerHost, Count: menuServerCount,
			Status: source.StatusConnected, Counted: true,
		},
		{Key: "plex:2", Name: "Plex", Count: 0, Status: source.StatusSignIn, Counted: false},
	}
}

// compactSearchState returns the search the 80x24 board shows for "boards":
//   - Local answered in 18 ms.
//   - Jellyfin failed with HTTP 500.
//   - Navidrome is still searching.
//   - Plex is out of search.
//
// Parameters:
//   - t: the test.
//   - rows: the lines inside the panel.
//
// Returns:
//   - *searchview.State: the search, with the input in focus.
func compactSearchState(t *testing.T, rows int) *searchview.State {
	t.Helper()

	return boardSearch(t, &searchBoard{
		members: library.IdleSearchMembers(t), query: "boards", rows: rows,
		asker: library.SearchAsker{
			Answers: map[string]search.Answer{
				source.LocalKey: {Results: library.SearchResults(), Took: 18 * time.Millisecond},
				jellyfinKey:     {Err: library.ErrHTTP500, Took: 30 * time.Millisecond},
			},
			Pending: []string{navidromeKey},
		},
	})
}

// wideSearchState returns the search the 120x36 board shows for "boards":
//   - Local answered in 18 ms.
//   - Jellyfin is still searching.
//   - Navidrome timed out.
//   - Plex is out of search.
//
// Parameters:
//   - t: the test.
//   - rows: the lines inside the panel.
//
// Returns:
//   - *searchview.State: the search, with the input in focus.
func wideSearchState(t *testing.T, rows int) *searchview.State {
	t.Helper()

	return boardSearch(t, &searchBoard{
		members: library.IdleSearchMembers(t), query: "boards", rows: rows,
		asker: library.SearchAsker{
			Answers: map[string]search.Answer{
				source.LocalKey: {Results: library.SearchResults(), Took: 18 * time.Millisecond},
				navidromeKey:    {Err: search.ErrTimedOut, Took: 5 * time.Second},
			},
			Pending: []string{jellyfinKey},
		},
	})
}

// markSearchBoard marks the favorites of the 120x36 Search board: the albums Music Has the
// Right to Children and Tomorrow’s Harvest, and the tracks Roygbiv and Music Is Math.
//
// Parameters:
//   - vw: the state to set up, which shows the board's search.
func markSearchBoard(vw *boardState) {
	for album := range vw.search.Albums() {
		if slices.Contains([]string{"Music Has the Right to Children", "Tomorrow’s Harvest"}, album.Title) {
			vw.marks.Set(favorites.AlbumKey(&album), true)
		}
	}

	for track := range vw.search.Tracks() {
		if slices.Contains([]string{"Roygbiv", "Music Is Math"}, track.Title) {
			vw.marks.Set(favorites.TrackKey(track.Source, track.Ref), true)
		}
	}
}

// scopedBoardState returns the search the 120x36 single-source board shows for "boards", scoped to
// Navidrome. Navidrome answered in 41 ms with one artist, nine albums and 50 tracks, the most a
// search of one source asks it for. The panel is rows lines tall inside.
func scopedBoardState(t *testing.T, rows int) *searchview.State {
	t.Helper()

	board := library.SearchResults()
	found := catalog.Results{
		Artists: []catalog.Artist{{Source: "subsonic:1", Ref: "ar-1", Name: "Boards of Canada", Albums: 9}},
		Albums:  slices.Clone(board.Albums),
		Tracks:  slices.Clone(board.Tracks[:10]),
	}

	for _, album := range []catalog.Album{
		{Title: "Twoism", Year: 1995}, {Title: "Hi Scores", Year: 1996}, {Title: "Peel Session", Year: 1999},
	} {
		album.Source, album.Ref, album.Artist = "subsonic:1", album.Title, "Boards of Canada"
		found.Albums = append(found.Albums, album)
	}

	found.Tracks = append(found.Tracks, catalog.Track{
		Source: "subsonic:1", Ref: "tr-11", Title: "Turquoise Hexagon Sun", Artist: "Boards of Canada",
		Album: "Hi Scores", Duration: designtest.MinSec(5, 7),
	})

	for len(found.Tracks) < scopeLimit {
		found.Tracks = append(found.Tracks, board.Tracks[len(found.Tracks)%len(board.Tracks)])
	}

	return boardSearch(t, &searchBoard{
		members: library.IdleSearchMembers(t), query: "boards", scope: navidromeKey, rows: rows,
		asker: library.SearchAsker{
			Answers: map[string]search.Answer{navidromeKey: {Results: found, Took: 41 * time.Millisecond}},
		},
	})
}
