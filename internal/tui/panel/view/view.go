// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"image/color"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Pointer is a view as the pointer acts on it. Each act gives the tag of the zone it hit, and the
// view takes it only for a zone of its own. That lets the TUI offer each act to its views one
// after another.
type Pointer interface {
	// Click acts on a click of the zone with tag.
	Click(tag any) (tea.Cmd, bool)
	// DoubleClick acts on a double-click of the zone with tag, such as playing a row.
	DoubleClick(tag any) (tea.Cmd, bool)
	// Scroll acts on a step of the wheel over the zone with tag, where key is the step as a list
	// key, such as down.
	Scroll(tag any, key string) (tea.Cmd, bool)
	// Context acts on a right click of the zone with tag. On a row it puts the cursor there, as a
	// click does, and returns the row's title and the entries of its context menu that are the
	// view's own, with what moving the cursor started. It reports false for a zone with no menu.
	Context(tag any) (ContextMenu, tea.Cmd, bool)
	// CursorZone returns the tag of the zone under the view's cursor, whose menu the menu key
	// opens as a right click on the zone would, or nil while the cursor is on no row.
	CursorZone() any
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
	// Marked appends the keys of the rows that can show a favorite's mark to the keys passed in.
	// The keys are of the rows the view shows and those near them alone, even after the view has
	// loaded many more. The TUI looks them up in the favorites for [Frame.Marks]. A queued radio
	// stream's key is [favorites.StreamKey].
	Marked(keys []favorites.Key) []favorites.Key
}

// View is a tab's view as the TUI runs it. The TUI opens it as its tab shows, sizes it to the main
// panel, hands it the key presses and the messages while its tab shows, and draws it. Each act
// reports whether the view took it. A view whose panel has no room, as in a layout without
// the main panel, is resized to an empty area and closes its menus. While the main panel shows the
// view, the TUI reads it as [Shown]. Only the update loop calls a view.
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
	// Help returns the keys of its own the view takes as it shows now, which the help overlay
	// names after the global groups under a heading such as SOURCES. A view whose keys the global
	// groups name returns a group with no entries.
	Help() keymap.Group
}

// Frame is what the TUI hands each view's draw beside the view's own state: what plays, which rows
// are favorites, the zones of the controls the TUI acts on, and the album covers.
type Frame struct {
	// Playback is the latest playback snapshot.
	Playback *playback.State
	// Marks tells which rows are favorites.
	Marks Marks
	// Control returns the zone of a player control, named by its key, such as the repeat key. A
	// click on it does what the key does.
	Control func(key string) any
	// Covers holds the album covers drawn so far.
	Covers Covers
}

// PlaybackMsg hands every view each new playback snapshot as it arrives, whether its tab shows
// or not, so a view can follow what changes between snapshots.
type PlaybackMsg struct {
	// State is the snapshot.
	State *playback.State
}

// Relist is why the active source's listing starts over.
type Relist int

// Pick is how a click with a modifier held picks rows of a view whose rows the user picks several
// of, as a desktop list selects them.
type Pick int

// ListingMsg tells every view that the active source's listing starts over, and why, so a view
// that lists the active source while its tab is hidden lists it again. A dropped artist filter
// starts the Albums view's listing over in the generation it was in. Every other reason comes with
// a new generation.
type ListingMsg struct {
	// Why is why the listing starts over.
	Why Relist
}

// TabKeyMsg tells every view that a tab opened by its key, or that the TUI moves to another
// place. A view that shows a detail closes it and shows its listing again.
type TabKeyMsg struct{}

// Covers holds the album covers the TUI has loaded for the terminal's graphics.
type Covers interface {
	// Cover returns the cover of an album at a size on a background, or nil while it has not
	// loaded and the placeholder shows.
	Cover(source, album string, size artwork.TileSize, bg color.Color) *artwork.Tile
}

// How a click with a modifier held picks rows.
const (
	// PickOne picks the row clicked, or drops it while it is picked, as ctrl and a click do.
	PickOne Pick = iota + 1
	// PickRange picks the rows from the anchor to the row clicked, in place of the rows picked
	// before, as shift and a click do.
	PickRange
)

// Why the active source's listing starts over.
const (
	// Switched is another source becoming active, as a pick, a step through the sources or the
	// removal of the active source makes it. What a view kept of the source before it, such as an
	// artist filter or an album's detail, means nothing to the new one.
	Switched Relist = iota + 1
	// Refreshed is the active source dropping what its browser keeps, so its listings are asked
	// for again from the top.
	Refreshed
	// Rescanned is the active source's listings changing behind it, as a scan of the local files
	// or a new copy of a server's listings changes them. A view lists them again in place, with
	// its cursor kept on its row.
	Rescanned
	// Unfiltered is the artist filter dropped, as leaving an artist's albums drops it.
	Unfiltered
)
