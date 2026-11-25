// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/header"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tabs"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/tabstrip"
)

// renderOn draws one frame on a canvas of the frame's size, which it clears first, as the chrome
// draws the screen the TUI state shows. Only the full layout draws album covers. The compact
// layout's views keep their art placeholders, as its board shows them.
//
// Parameters:
//   - cv: the canvas, whose size is the window's.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func renderOn(cv *canvas.Canvas, st *playback.State, vw *view, pal *style.Palette) {
	shown := vw

	if layout.For(cv.Width(), cv.Height()) == layout.Compact {
		plain := *vw

		plain.artwork = nil
		shown = &plain
	}

	chrome.Draw(cv, shown.screen(st, pal), pal)
}

// screen returns what one frame shows of the TUI state: the breadcrumb, the search box, the tabs,
// the sidebar, the players and the Up next panel, the toasts and the help overlay, with the main
// panel and the dialogs drawn by the TUI. While the Search, Now playing or Settings view shows in
// the open tab's place, no tab is highlighted.
//
// Parameters:
//   - st: the playback state to show.
//   - pal: the styles to draw with, whose surface color the player's cover loads against.
//
// Returns:
//   - *chrome.Screen: the screen.
func (vw *view) screen(st *playback.State, pal *style.Palette) *chrome.Screen {
	open := int(vw.panel.Tabs().Current())
	if vw.panel.Cover().TabHidden() {
		open = 0
	}

	look := vw.upNext.Look()
	if vw.focus == focusUpNext {
		look = vw.upNext.FocusedLook(st)
	}

	screen := &chrome.Screen{
		Main: func(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
			vw.panel.Draw(cv, area, st, vw.artwork, pal)
		},
		Dialogs: vw.dialogs.Draw,
		Box:     header.Box(vw.panel.Cover().Search().Box()), Toasts: &vw.toasts, Help: nil, Crumbs: vw.panel.Crumbs(),
		Tabs: stripTabs(vw.panel.Tabs()), Sidebar: vw.sidebarList(st), UpNext: look, Open: open,
		Playing: vw.playing(st, pal.Theme.Color(theme.Surface)), Focused: vw.focus == focusMain,
	}

	if vw.help.Open {
		screen.Help = helpGroups(vw)
	}

	return screen
}

// stripTabs returns the tabs of the tab strip, in strip order.
//
// Parameters:
//   - all: the tabs.
//
// Returns:
//   - []tabstrip.Tab: the tabs.
func stripTabs(all *tabs.Tabs) []tabstrip.Tab {
	numbers := panelview.AllTabs()
	strip := make([]tabstrip.Tab, 0, len(numbers))

	for _, each := range numbers {
		spec := all.Spec(each)

		strip = append(strip, tabstrip.Tab{Title: spec.Tab.Title, Number: int(spec.Tab.Number)})
	}

	return strip
}
