// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// addMenu is the state of the add source menu, which hangs under the Sources panel's add source
// button and lists the kinds of source to add.
type addMenu struct {
	// cursor is the position of the highlighted kind.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
}

// subsonicKindCopy names Navidrome and the other Subsonic servers in the add source menu, which
// names Jellyfin and Plex servers as the first run's buttons do.
const subsonicKindCopy = "Navidrome / Subsonic"

// CloseMenu closes the add source menu, if it is open.
func (s *State) CloseMenu() {
	if s.MenuOpen() {
		s.adding.open = false
	}
}

// MenuKey handles a key press while the add source menu is open:
//   - the movement keys move the cursor.
//   - enter closes the menu and picks the kind under it, whose flow the caller opens at once.
//   - esc or the add source key closes the menu.
//
// The quit keys still quit, and every other key does nothing until the menu closes.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: tea.Quit for a quit key, or nil.
//   - string: the kind enter picked, such as [accounts.KindJellyfin], or "" for any other key.
func (s *State) MenuKey(key string) (tea.Cmd, string) {
	kinds := addKinds()

	switch key {
	case "q", keymap.Quit:
		return tea.Quit, ""
	case keymap.Up, "k", keymap.Down, "j":
		s.adding.cursor = paging.Moved(s.adding.cursor, len(kinds), 0, key)
	case keymap.Enter:
		s.adding.open = false

		return nil, kinds[max(min(s.adding.cursor, len(kinds)-1), 0)]
	case keymap.Esc, addSourceKey:
		s.adding.open = false
	default:
		// Other keys wait for the menu to close.
	}

	return nil, ""
}

// MenuOpen reports whether the add source menu shows. A nil view, as a model leaves it before
// the view is built, shows none.
//
// Returns:
//   - bool: whether the menu is open.
func (s *State) MenuOpen() bool {
	return s != nil && s.adding.open
}

// OpenMenu opens the add source menu with the cursor on its first kind.
func (s *State) OpenMenu() {
	s.adding = addMenu{cursor: 0, open: true}
}

// PickKind picks the kind at an index of the add source menu and closes the menu, as enter does
// with the cursor on it.
//
// Parameters:
//   - index: the kind's place in the menu.
//
// Returns:
//   - string: the kind, whose flow the caller opens at once.
func (s *State) PickKind(index int) string {
	s.adding.cursor = index

	_, kind := s.MenuKey(keymap.Enter)

	return kind
}

// addKinds returns the kinds of source the add source menu lists, in the board's order.
//
// Returns:
//   - []string: Jellyfin, Navidrome / Subsonic, Plex, SoundCloud and YouTube.
func addKinds() []string {
	return []string{
		accounts.KindJellyfin, accounts.KindSubsonic, accounts.KindPlex, accounts.KindSoundCloud,
		accounts.KindYouTube,
	}
}

// addButton returns the add source button the Sources panel shows at the right of its top
// border, in the accent fill.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the button, as the panel's menus.
func addButton(pal *style.Palette) []style.Segment {
	return []style.Segment{
		{
			Style: pal.Style(theme.AccentFg, theme.Accent, true),
			Text:  " " + style.GlyphAdd + " " + signin.AddSourceCopy + " ",
		},
	}
}

// drawAddMenu draws the open add source menu under the Sources panel's add source button, as the
// sort menu is drawn. Its right border is under the button's last cell.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the Sources panel, including its border.
//   - adding: the menu.
//   - zones: the tags of the menu's box and entries.
//   - pal: the styles to draw with.
func drawAddMenu(cv *canvas.Canvas, panel *layout.Rect, adding *addMenu, zones *Zones, pal *style.Palette) {
	if !adding.open {
		return
	}

	plain := pal.Style(theme.Text, theme.Surface, false)
	kinds := addKinds()
	rows := make([]menu.Row, 0, len(kinds))

	for _, kind := range kinds {
		rows = append(rows, menu.Row{
			Mark: "", Name: kindLabel(kind), Label: "", MarkStyle: plain, NameStyle: plain, LabelStyle: plain,
		})
	}

	button := addButton(pal)
	end := style.MenusCol(panel, button) + style.MenusWidth(button) - 1
	geometry := menu.Layout{
		BoxTag: zones.MenuBox, ItemTag: zones.MenuItem,
		Rows: rows, Cursor: adding.cursor, Inset: menu.PlainInset, Chrome: menu.PlainChrome, End: end, LabelCells: 0,
		Rule: 0,
	}

	menu.Draw(cv, panel, end, &geometry, pal)
}

// kindLabel names a kind of source in the add source menu: Navidrome / Subsonic for the
// Subsonic servers, and as the cards name it otherwise.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - string: the name.
func kindLabel(kind string) string {
	if kind == accounts.KindSubsonic {
		return subsonicKindCopy
	}

	return sourcecard.KindLabel(kind)
}
