// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package frame

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/sidebar"
)

// SidebarValues returns what the sidebar lists:
//   - the Library views with their icons, and the length of the queue for the Queue view.
//   - gofi's built-in lists.
//   - the Sources view as the SOURCES header.
//   - the sources with their status and their count of what the open view counts.
//
// The open view and the source it lists are selected. While the Playlists view shows the detail of a built-in
// list, that list's row is selected in the view's place.
//
// While the Playlists view is open, that source is the view's own, or none for gofi's own playlists, and
// otherwise the active source.
//
// No view is selected while the Search or the Now playing view shows in the open view's place. Settings is
// selected while the Settings view shows.
//
// The cursor shows while the sidebar has focus.
//
// While the first run shows and the user has added no server, the sidebar lists no source.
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

// builtinLists returns gofi's built-in lists as the sidebar lists them, Favorites and Recently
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
