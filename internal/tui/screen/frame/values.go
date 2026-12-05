// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package frame

import (
	"image/color"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/header"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/player/full"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
	"github.com/nicholas-fedor/gofi/internal/tui/sidebar"
	"github.com/nicholas-fedor/gofi/internal/tui/tabstrip"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// Focus is the panel of the full layout that has focus.
//
// The panel with focus draws its border in the focus color and takes the list keys.
type Focus int

// Deps is what [Regions] builds each frame's values from.
type Deps struct {
	// Panel is the main panel.
	Panel *panel.Panel
	// UpNext is the Up next panel and the queue above the Mini player.
	UpNext *upnext.Panel
	// Dialogs holds the dialogs over the screen.
	Dialogs *dialog.Host
	// Toasts is the stack of toasts drawn over the main panel.
	Toasts *toast.Stack
	// Art holds the album covers the art tiles draw, or is nil to draw only placeholders.
	Art *artwork.Artwork
	// Help is the state of the help overlay.
	Help *help.State
	// Side is the sidebar's cursor, which shows while the sidebar has focus.
	Side *sidebar.Cursor
	// Follower holds the sources, which fetch the covers.
	Follower *sourcelist.Follower
	// End is what the time at the end of the players' progress shows.
	End *transport.EndTime
}

// Regions builds what each region of the screen shows in a frame, and holds which panel has focus.
type Regions struct {
	// panel is the main panel.
	panel *panel.Panel
	// upnext is the Up next panel and the queue above the Mini player.
	upnext *upnext.Panel
	// dialogs holds the dialogs over the screen.
	dialogs *dialog.Host
	// toasts is the stack of toasts drawn over the main panel.
	toasts *toast.Stack
	// art holds the album covers the art tiles draw, or is nil to draw only placeholders.
	art *artwork.Artwork
	// help is the state of the help overlay.
	help *help.State
	// side is the sidebar's cursor.
	side *sidebar.Cursor
	// follower holds the sources, which fetch the covers.
	follower *sourcelist.Follower
	// end is what the time at the end of the players' progress shows.
	end *transport.EndTime
	// focus is the panel of the full layout that has focus.
	focus Focus
}

// Panels that take focus.
//
// The main panel is the zero Focus, and the only panel with focus in the compact layout.
const (
	// FocusMain is the main panel, which shows the open view.
	FocusMain Focus = iota
	// FocusSidebar is the sidebar, whose cursor opens a view or picks a source.
	FocusSidebar
	// FocusUpNext is the Up next panel of wide windows, whose cursor jumps to an entry or removes
	// it.
	FocusUpNext
)

// New returns the regions of the screen, with the main panel in focus.
//
// Parameters:
//   - deps: what the regions show.
//
// Returns:
//   - *Regions: the regions.
func New(deps *Deps) *Regions {
	return &Regions{
		panel: deps.Panel, upnext: deps.UpNext, dialogs: deps.Dialogs, toasts: deps.Toasts, art: deps.Art,
		help: deps.Help, side: deps.Side, follower: deps.Follower, end: deps.End, focus: FocusMain,
	}
}

// Focus returns the panel of the full layout that has focus.
//
// Returns:
//   - Focus: the panel.
func (r *Regions) Focus() Focus {
	return r.focus
}

// LoadArt loads the covers of the art tiles a frame shows, each from its album's source.
//
// [artwork.Artwork.Fetch] picks the sources. A source that fetches no covers keeps the
// placeholder.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//   - st: the playback state.
//   - th: the theme the covers load against.
//
// Returns:
//   - tea.Cmd: one command per cover to load, or nil.
func (r *Regions) LoadArt(width, height int, st *playback.State, th *theme.Theme) tea.Cmd {
	if !r.art.Loads() {
		return nil
	}

	wanted := wantedArt(width, height, st, r.panel.Art)

	return r.art.Fetch(th, wanted, r.follower.ArtFetcher)
}

// SetFocus gives a panel of the full layout the focus.
//
// Parameters:
//   - to: the panel.
func (r *Regions) SetFocus(to Focus) {
	r.focus = to
}

// SidebarValues returns what the sidebar lists: the Library views with their icons, the length of
// the queue for the Queue view, gofi's built-in lists and the Sources view as the SOURCES header,
// then the sources with their status and their count of what the open view counts.
//
// The open view and the source it lists are selected. While the Playlists view shows the detail of
// a built-in list, that list's row is selected in the view's place. While the Playlists view is open, that source
// is the view's own, which is none for gofi's own playlists. Otherwise it is the active source. No
// view is selected while the Search or the Now playing view shows in the open view's place.
// Settings is selected while the Settings view shows. The cursor shows while the sidebar has focus.
// While the first run shows and no server was added, the sidebar lists no source.
//
// Parameters:
//   - st: the playback state, whose queue length the Queue view shows.
//
// Returns:
//   - sidebar.Values: the sidebar.
func (r *Regions) SidebarValues(st *playback.State) sidebar.Values {
	listed := r.panel.Listed().Choices()
	side := sidebar.Values{
		Views: make([]sidebar.View, 0, len(panelview.AllTabs())), Lists: nil,
		Sources: make([]sidebar.Source, 0, len(listed)),
		Cursor:  -1, Open: int(r.panel.Tabs().Current()), OpenList: "", Active: r.panel.Listed().Marked(),
		Settings: r.panel.Cover().Settings() != nil,
		Empty:    r.dialogs.BeneathOpen() && len(listed) <= 1,
	}

	if r.panel.Cover().TabHidden() {
		side.Open = 0
	}

	if r.focus == FocusSidebar {
		side.Cursor = max(r.side.At(), 0)
	}

	for _, each := range panelview.AllTabs() {
		spec := r.panel.Tabs().Spec(each)
		note := ""

		if each == panelview.TabQueue && len(st.Queue) > 0 {
			note = strconv.Itoa(len(st.Queue))
		}

		side.Views = append(side.Views, sidebar.View{
			Icon: spec.Tab.Icon, Title: spec.Tab.Title, Note: note, Number: int(each),
			Header: each == panelview.TabSources,
		})
	}

	side.Lists, side.OpenList = r.builtinLists(side.Open)

	for i := range listed {
		look := sourcecard.Listed(listed[i].Status)
		label, tone := sourcecard.Label(&look, listed[i].Count, listed[i].Counted)

		side.Sources = append(side.Sources, sidebar.Source{
			Name: listed[i].Name, Mark: look.Mark, Label: label, Tone: look.Tone, LabelTone: tone,
		})
	}

	return side
}

// Values returns what one frame shows: the breadcrumb, the search box, the tabs, the sidebar, the
// players and the Up next panel, the toasts and the help overlay, with the main panel and the
// dialogs as the functions that draw them.
//
// While the Search, Now playing or Settings view shows in the open tab's place, no tab is
// highlighted.
//
// Parameters:
//   - st: the playback state to show.
//   - pal: the styles to draw with, whose surface color the player's cover loads against.
//
// Returns:
//   - *Values: what the frame shows.
func (r *Regions) Values(st *playback.State, pal *style.Palette) *Values {
	open := int(r.panel.Tabs().Current())
	if r.panel.Cover().TabHidden() {
		open = 0
	}

	look := r.upnext.Look()
	if r.focus == FocusUpNext {
		look = r.upnext.FocusedLook(st)
	}

	vals := &Values{
		Main: func(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
			r.panel.Draw(cv, area, st, r.art, pal)
		},
		Dialogs: r.dialogs.Draw,
		Box:     header.Box(r.panel.Cover().Search().Box()), Toasts: r.toasts, Help: nil, Crumbs: r.panel.Crumbs(),
		Tabs: r.stripTabs(), Sidebar: r.SidebarValues(st), UpNext: look, Open: open,
		Playing: r.playing(st, pal.Theme.Color(theme.Surface)), Focused: r.focus == FocusMain,
	}

	if r.help.Open {
		vals.Help = r.helpGroups()
	}

	return vals
}

// builtinLists returns gofi's built-in lists as the sidebar lists them, Favorites then Recently
// played, while the Playlists view lists gofi's own playlists.
//
// Parameters:
//   - open: the number of the view that shows, or 0 while none is selected.
//
// Returns:
//   - []sidebar.List: the lists, or nil while gofi keeps no playlists.
//   - string: the Ref of the list whose detail the Playlists view shows, or "".
func (r *Regions) builtinLists(open int) ([]sidebar.List, string) {
	lists := r.panel.PlaylistsView()
	if !lists.KeepsOwn() {
		return nil, ""
	}

	shown := ""
	if open == int(panelview.TabPlaylists) {
		shown = lists.BuiltinOpen()
	}

	return []sidebar.List{
		{Icon: style.GlyphStarOutline, Title: library.FavoritesTitle, Ref: library.FavoritesRef},
		{Icon: style.GlyphRecent, Title: library.RecentTitle, Ref: library.RecentRef},
	}, shown
}

// helpGroups returns the groups of keys the help overlay lists: the global table, with the tab
// keys, the grid key and the seek step the screen binds, and the group of the open view.
//
// Returns:
//   - []keymap.Group: the groups, from the left of the overlay.
func (r *Regions) helpGroups() []keymap.Group {
	views := panelview.AllTabs()
	viewKeys := make([]string, 0, len(views))

	for _, each := range views {
		viewKeys = append(viewKeys, each.Key())
	}

	groups := help.Groups(&help.Bindings{
		Views: viewKeys, Grid: keymap.ViewToggle, Seek: transport.SeekStep, Jump: transport.SeekJump,
	})

	return append(groups, r.panel.Cover().Help()...)
}

// playing returns what the players show beside the playback state: the favorite mark after the
// current item's title, the control icons, the current track's cover, the up next cursor, and how the
// current item's source is named.
//
// A source the sidebar does not list is named by its kind, with the connected mark for internet
// radio and the unchecked mark for any other source.
//
// Parameters:
//   - st: the playback state.
//   - surface: the color of the panel behind the cover.
//
// Returns:
//   - player.Playing: what the players show.
func (r *Regions) playing(st *playback.State, surface color.Color) player.Playing {
	shown := player.Playing{
		State: st, Icons: r.art.Icons(), Cover: r.art.Playing(st, full.PlayerTile(), surface),
		Source: player.SourceName{Name: "", Mark: "", Tone: ""}, Mark: r.panel.Marks().Playing(st),
		Cursor: r.upnext.Cursor(), End: *r.end,
	}

	item, ok := st.NowPlaying()
	if !ok {
		return shown
	}

	listed := r.panel.Listed()
	look := sourcecard.Listed(listed.Status(item.Source))

	shown.Source = player.SourceName{Name: listed.SourceName(item.Source), Mark: look.Mark, Tone: look.Tone}

	return shown
}

// stripTabs returns the tabs of the tab strip, in strip order.
//
// Returns:
//   - []tabstrip.Tab: the tabs.
func (r *Regions) stripTabs() []tabstrip.Tab {
	numbers := panelview.AllTabs()
	strip := make([]tabstrip.Tab, 0, len(numbers))

	for _, each := range numbers {
		spec := r.panel.Tabs().Spec(each)

		strip = append(strip, tabstrip.Tab{Title: spec.Tab.Title, Number: int(spec.Tab.Number)})
	}

	return strip
}

// wantedArt returns the art tiles a frame of a size shows, as [Draw] draws them.
//
// Those are the covers of the main panel, in the full and compact layouts, and the current entry's
// cover in the full layout's Now playing panel. The mini layouts draw no cover.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//   - st: the playback state.
//   - shown: returns the tiles the main panel shows in its area.
//
// Returns:
//   - []artwork.Want: the tiles, in no particular order.
func wantedArt(width, height int, st *playback.State, shown func(area layout.Rect) []artwork.Want) []artwork.Want {
	mode := layout.For(width, height)
	if !layout.Browses(mode) {
		return nil
	}

	var wanted []artwork.Want

	if key, ref := st.Cover(); key != "" && mode == layout.Full {
		wanted = append(wanted, artwork.Want{Source: key, Album: ref, BG: theme.Surface, Size: full.PlayerTile()})
	}

	return append(wanted, shown(layout.MainPanel(width, height))...)
}
