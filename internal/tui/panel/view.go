// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Pointer is a view as the pointer acts on it. Each act names the tag of the zone it hit, and the
// view takes it only for a zone of its own. So the TUI offers each act to its views in turn.
type Pointer interface {
	// Click acts on a click of the zone with tag.
	Click(tag any) (tea.Cmd, bool)
	// DoubleClick acts on a double-click of the zone with tag, such as playing a row.
	DoubleClick(tag any) (tea.Cmd, bool)
	// Scroll acts on a step of the wheel over the zone with tag, where key is the step as a list
	// key, such as down.
	Scroll(tag any, key string) (tea.Cmd, bool)
}

// Shown is a view as the TUI reads it while the main panel shows it: the row under its cursor,
// which the shared keys act on, the rows that show a favorite's mark, the covers it shows and its
// place in the breadcrumb.
type Shown interface {
	// Art returns the art tiles the view's panel shows in area, border included, whose covers the
	// TUI loads for [Frame.Covers].
	Art(area layout.Rect) []artwork.Want
	// Crumbs returns the view's place for the header's breadcrumb, its title first, such as the
	// Albums title and the album its detail shows.
	Crumbs() []string
	// Focused returns the row under the cursor, or false when the view shows none.
	Focused() (Row, bool)
	// Marked appends to keys the keys of the rows the view holds that show a favorite's mark,
	// which the TUI asks the favorites about for [Frame.Marks]. A queued radio stream's key is
	// [favorites.StreamKey].
	Marked(keys []favorites.Key) []favorites.Key
}

// View is a tab's view as the TUI runs it. The TUI opens it as its tab shows, sizes it to the main
// panel, hands it the key presses and the messages while its tab shows, and draws it. Each act
// reports whether the view took it. A view whose panel has no room, as in a layout without
// the main panel, is resized to an empty area and closes its menus. While the main panel shows the
// view, the TUI reads it as [Shown]. Only the update loop calls a view.
//
//nolint:iface // Declared once here for the TUI, which holds the tab views as it.
type View interface {
	Pointer
	Shown

	// Open readies the view as its tab shows, such as by loading its first page.
	Open() tea.Cmd
	// Resize fits the view to the main panel, border included.
	Resize(area layout.Rect) tea.Cmd
	// Key acts on a key press, as [tea.KeyPressMsg.String] names it, with the text it types.
	Key(key, text string) (tea.Cmd, bool)
	// Update takes a message the view's own commands sent, a [PlaybackMsg] the TUI hands every
	// view, or text pasted while the view types.
	Update(msg tea.Msg) (tea.Cmd, bool)
	// Draw draws the view's panel in area, border included.
	Draw(cv *canvas.Canvas, area *layout.Rect, frame *Frame, pal *style.Palette)
	// Menu reports whether the view shows an open menu. While it does, the TUI hands the view
	// every key press and click ahead of its own keys and zones, and the view leaves only the
	// quit keys to the TUI.
	Menu() bool
	// Typing reports whether a field of the view has the focus. While it does, the TUI hands the
	// view every key press and the pasted text ahead of its own keys, and the main panel keeps the
	// focus. The view leaves ctrl+c to the TUI, which quits.
	Typing() bool
}
