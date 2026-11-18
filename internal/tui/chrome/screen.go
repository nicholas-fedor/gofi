// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/header"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/player/compact"
	"github.com/nicholas-fedor/gofi/internal/tui/player/full"
	"github.com/nicholas-fedor/gofi/internal/tui/player/mini"
	"github.com/nicholas-fedor/gofi/internal/tui/sidebar"
	"github.com/nicholas-fedor/gofi/internal/tui/tabstrip"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// Screen is what one frame shows: the chrome's parts as values, and what the TUI draws itself as
// functions the chrome calls in their place.
type Screen struct {
	// Box is the header's search box.
	Box header.Box
	// Main draws the main panel in its area: the open view, or the view that shows in its place.
	Main func(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette)
	// Dialogs draws the dialogs over the frame, or is nil while none shows.
	Dialogs func(cv *canvas.Canvas, pal *style.Palette)
	// Toasts are the toasts, which show over the main panel.
	Toasts *toast.Stack
	// Playing is what the players show.
	Playing player.Playing
	// Help is the help overlay's groups while it shows, or nil.
	Help []keymap.Group
	// Crumbs is the breadcrumb after gofi's name, the last one being the current place.
	Crumbs []string
	// Tabs are the tabs of the compact layout's tab strip, in strip order.
	Tabs []tabstrip.Tab
	// Sidebar is what the full layout's sidebar lists.
	Sidebar sidebar.Values
	// UpNext is how the full layout's Up next panel shows: how far it is scrolled, and its cursor.
	UpNext upnext.Look
	// Open is the number of the tab the strip highlights, or 0 while none is.
	Open int
	// Focused reports whether the main panel has focus, rather than the sidebar or the Up next
	// panel.
	Focused bool
}

// Draw draws one frame in the layout the window's size picks. Below the smallest player it draws
// the too small notice. The full and compact layouts draw the chrome around the main panel, then
// the toasts over the main panel, the dialogs, and the help overlay over everything while it
// shows. The help overlay covers every zone, so a click anywhere closes it. The mini layout draws
// the player and the queue above it alone.
//
// Parameters:
//   - cv: the canvas, sized to the window and cleared.
//   - screen: what the frame shows.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, screen *Screen, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()
	mode := layout.For(width, height)

	switch mode {
	case layout.TooSmall:
		drawTooSmall(cv, pal)
	case layout.Full:
		drawFull(cv, screen, pal)
	case layout.Compact:
		drawCompact(cv, screen, pal)
	case layout.Mini:
		if divider, ok := mini.Draw(cv, &screen.Playing, pal); ok {
			upnext.DrawMiniQueue(cv, screen.Playing.State, screen.Playing.Cursor, divider, pal)
		}
	default:
		// layout.For returns only the modes above.
	}

	if !layout.Browses(mode) {
		return
	}

	area := layout.MainPanel(width, height)

	screen.Toasts.Draw(cv, &area, pal, ToastTag)

	if screen.Dialogs != nil {
		screen.Dialogs(cv, pal)
	}

	if screen.Help != nil {
		over := dialog.Area(width, height)

		help.Draw(cv, &over, screen.Help, pal)
		cv.Mark(0, 0, width, height, help.CloseZone{})
	}
}

// drawFull draws the full layout: the header, the sidebar, the main panel, the Up next panel on
// the right of wide windows, and the Now playing panel across the bottom. The window's background
// is the surface color, and the main panel keeps the darker background. The panel with focus
// draws its border in the focus colors, and the main panel draws its own without them while the
// sidebar or the Up next panel has focus.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - screen: what the frame shows.
//   - pal: the styles to draw with.
func drawFull(cv *canvas.Canvas, screen *Screen, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()

	cv.Fill(0, 0, width, height, pal.Style(theme.Text, theme.Surface, false))
	header.Draw(cv, screen.Crumbs, screen.Box, layout.Full, pal)
	sidebar.Draw(cv, &screen.Sidebar, pal)

	if layout.ShowsUpNext(width, height) {
		panel := layout.Rect{
			Col: width - layout.UpNextWidth, Row: layout.FullTop, Width: layout.UpNextWidth,
			Height: layout.PanelHeight(height),
		}

		upnext.DrawPanel(cv, &panel, screen.Playing.State, &screen.UpNext, pal)
	}

	main := layout.MainPanel(width, height)
	mainPal := *pal

	mainPal.Blurred = !screen.Focused

	screen.Main(cv, &main, &mainPal)
	full.Draw(cv, &screen.Playing, pal)
}

// drawCompact draws the compact layout: the header, the tab strip, the main panel and the player.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - screen: what the frame shows.
//   - pal: the styles to draw with.
func drawCompact(cv *canvas.Canvas, screen *Screen, pal *style.Palette) {
	header.Draw(cv, screen.Crumbs, screen.Box, layout.Compact, pal)
	tabstrip.Draw(cv, 1, screen.Tabs, screen.Open, pal)

	main := layout.MainPanel(cv.Width(), cv.Height())

	screen.Main(cv, &main, pal)
	compact.Draw(cv, &screen.Playing, pal)
}

// Art returns the art tiles a frame of a size shows, as Draw draws them. In the full layout,
// those are the current entry's cover in the Now playing panel and the covers of the main panel.
// The compact and mini layouts draw no cover.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//   - st: the playback state.
//   - panel: returns the tiles the main panel shows in its area.
//
// Returns:
//   - []artwork.Want: the tiles, in no particular order.
func Art(width, height int, st *playback.State, panel func(area layout.Rect) []artwork.Want) []artwork.Want {
	if layout.For(width, height) != layout.Full {
		return nil
	}

	var wanted []artwork.Want

	if item, playing := st.NowPlaying(); playing {
		wanted = append(wanted, artwork.Want{
			Source: item.Source, Album: item.AlbumRef, BG: theme.Surface, Size: full.PlayerTile(),
		})
	}

	return append(wanted, panel(layout.MainPanel(width, height))...)
}
