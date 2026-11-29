// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package frame

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/build"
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

// Values is what one frame shows, with the main panel and the dialogs as functions [Draw] calls in
// their place.
type Values struct {
	// Box is the header's search box.
	Box header.Box
	// Main draws the main panel in its area: the open view, or the view that shows in its place.
	Main func(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette)
	// Dialogs draws the dialogs over the frame, or is nil while none shows.
	Dialogs func(cv *canvas.Canvas, pal *style.Palette)
	// Toasts are the toasts, which show over the main panel and the dialogs.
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

// Draw draws one frame in the layout the window's size picks.
//
// Below the smallest player it draws the too small notice. The full and compact layouts draw the
// regions around the main panel, then the dialogs. The toasts show over the main panel and the
// dialogs, and their zones lie over the dialogs' zones, so a click on a toast reaches it. The help
// overlay shows over everything while it shows. It covers every zone, so a click anywhere closes
// it. The mini layout draws the player and the queue above it alone.
//
// Parameters:
//   - cv: the canvas, sized to the window and cleared.
//   - vals: what the frame shows.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, vals *Values, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()
	mode := layout.For(width, height)

	switch mode {
	case layout.TooSmall:
		drawTooSmall(cv, pal)
	case layout.Full:
		drawFull(cv, vals, pal)
	case layout.Compact:
		drawCompact(cv, vals, pal)
	case layout.Mini:
		if divider, ok := mini.Draw(cv, &vals.Playing, pal); ok {
			upnext.DrawMiniQueue(cv, vals.Playing.State, vals.Playing.Cursor, divider, pal)
		}
	default:
		// layout.For returns only the modes above.
	}

	if !layout.Browses(mode) {
		return
	}

	area := layout.MainPanel(width, height)

	if vals.Dialogs != nil {
		vals.Dialogs(cv, pal)
	}

	vals.Toasts.Draw(cv, &area, pal)

	if vals.Help != nil {
		over := dialog.Area(width, height)

		help.Draw(cv, &over, vals.Help, pal)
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
//   - vals: what the frame shows.
//   - pal: the styles to draw with.
func drawFull(cv *canvas.Canvas, vals *Values, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()

	cv.Fill(0, 0, width, height, pal.Style(theme.Text, theme.Surface, false))
	header.Draw(cv, vals.Crumbs, vals.Box, layout.Full, pal)
	sidebar.Draw(cv, &vals.Sidebar, pal)

	if layout.ShowsUpNext(width, height) {
		panel := layout.Rect{
			Col: width - layout.UpNextWidth, Row: layout.FullTop, Width: layout.UpNextWidth,
			Height: layout.PanelHeight(height),
		}

		upnext.DrawPanel(cv, &panel, vals.Playing.State, &vals.UpNext, pal)
	}

	main := layout.MainPanel(width, height)
	mainPal := *pal

	mainPal.Blurred = !vals.Focused

	vals.Main(cv, &main, &mainPal)
	full.Draw(cv, &vals.Playing, pal)
}

// drawCompact draws the compact layout: the header, the tab strip, the main panel and the player.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - vals: what the frame shows.
//   - pal: the styles to draw with.
func drawCompact(cv *canvas.Canvas, vals *Values, pal *style.Palette) {
	header.Draw(cv, vals.Crumbs, vals.Box, layout.Compact, pal)
	tabstrip.Draw(cv, 1, vals.Tabs, vals.Open, pal)

	main := layout.MainPanel(cv.Width(), cv.Height())

	vals.Main(cv, &main, pal)
	compact.Draw(cv, &vals.Playing, pal)
}

// drawTooSmall draws the message shown below the minimum window size: gofi's name, then Window
// too small and the size the window needs.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - pal: the styles to draw with.
func drawTooSmall(cv *canvas.Canvas, pal *style.Palette) {
	// Rows of the message.
	const (
		nameRow = iota
		titleRow
		hintRow
	)

	cv.Text(1, nameRow, build.Name, pal.AccentBold, -1)
	cv.Text(1, titleRow, "Window too small", pal.Title, -1)
	cv.Text(1, hintRow, fmt.Sprintf("needs at least %d×%d", layout.MinWidth, layout.MinHeight), pal.Muted, -1)
}
