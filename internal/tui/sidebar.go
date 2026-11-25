// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/sidebar"
)

// sidebarList returns what the sidebar lists: the Library views with their icons, the length of the
// queue for the Queue view and the Sources view as the SOURCES header, then the sources with their
// status and their count of what the open view counts. The open view and the source it lists are
// selected. While the Playlists view is open, that source is the view's own, which is none for
// gofi's own playlists. Otherwise it is the active source. No view is selected while the Search or
// the Now playing view shows in the open view's place. Settings is selected while the Settings
// view shows. The cursor shows while the sidebar has focus. While the first run shows and no
// server was added, the sidebar lists no source.
//
// Parameters:
//   - st: the playback state, whose queue length the Queue view shows.
//
// Returns:
//   - sidebar.Values: the sidebar.
func (vw *view) sidebarList(st *playback.State) sidebar.Values {
	side := sidebar.Values{
		Views: make([]sidebar.View, 0, len(panelview.AllTabs())), Sources: make([]sidebar.Source, 0, len(vw.lineup)),
		Cursor: -1, Open: int(vw.panel.Tabs().Current()), Active: vw.active,
		Settings: vw.panel.Cover().Settings() != nil,
		Empty:    vw.dialogs.BeneathOpen() && len(vw.lineup) <= 1,
	}

	if vw.panel.Cover().TabHidden() {
		side.Open = 0
	}

	if vw.focus == focusSidebar {
		side.Cursor = max(vw.sidebar.At(), 0)
	}

	for _, each := range panelview.AllTabs() {
		spec := vw.panel.Tabs().Spec(each)
		note := ""

		if each == panelview.TabQueue && len(st.Queue) > 0 {
			note = strconv.Itoa(len(st.Queue))
		}

		side.Views = append(side.Views, sidebar.View{
			Icon: spec.Tab.Icon, Title: spec.Tab.Title, Note: note, Number: int(each),
			Header: each == panelview.TabSources,
		})
	}

	for i := range vw.lineup {
		look := sourcecard.Listed(vw.lineup[i].Status)
		label, tone := sourcecard.Label(&look, vw.lineup[i].Count, vw.lineup[i].Counted)

		side.Sources = append(side.Sources, sidebar.Source{
			Name: vw.lineup[i].Name, Mark: look.Mark, Label: label, Tone: look.Tone, LabelTone: tone,
		})
	}

	return side
}
