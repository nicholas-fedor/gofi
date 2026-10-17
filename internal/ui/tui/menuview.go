// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// statusLook is how a source's status shows beside its name.
type statusLook struct {
	// mark is the glyph before the name.
	mark string
	// word replaces the count after the name, or is "" when the count shows.
	word string
	// tone colors the mark and the word.
	tone theme.Token
}

// Source menu layout, from the source menu boards.
const (
	// menuNameInset is how far the source names start from the menu's left border: the border, a
	// space, the status mark and a space. The names start where sourcePickerCol says, from the
	// source picker's arrow.
	menuNameInset = 4
	// menuChrome is how many cells of a source menu row hold neither the name nor its label: the
	// two borders, the status mark, the spaces on either side of it and the space after the label.
	menuChrome = 6
	// menuCountCells is the least room a source menu's label takes: a count of five characters,
	// such as 1,046, so a menu of short counts keeps the width the source menu boards give it.
	menuCountCells = 5
)

// Status marks and words, from the source menu and sidebar boards.
const (
	// signInCopy replaces the count of a server that needs signing in again.
	signInCopy = "sign in"
	// offlineCopy replaces the count of a server that could not be reached.
	offlineCopy = "offline"
)

// drawSourceMenu draws the open source menu over the top of a panel, under its source picker,
// as [menu.Draw] places it, with each source's status mark and its count or status word.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the panel the menu hangs in, including its border.
//   - picker: the column of the source picker in the panel's top border.
//   - source: the menu, with its entries and cursor.
//   - pal: the styles to draw with.
func drawSourceMenu(cv *canvas.Canvas, panel *layout.Rect, picker int, source *sourceMenu, pal *style.Palette) {
	rows := make([]menu.Row, 0, len(source.entries))
	for i := range source.entries {
		rows = append(rows, menuRowOf(&source.entries[i], pal))
	}

	geometry := menu.Layout{
		BoxTag: menuBoxZone{}, ItemTag: menuItem,
		Rows: rows, Cursor: source.cursor, Inset: menuNameInset, Chrome: menuChrome, End: 0, LabelCells: menuCountCells,
		Rule: 0,
	}

	menu.Draw(cv, panel, picker, &geometry, pal)
}

// drawSortMenu draws the open sort menu over the top of a panel, under its sort picker, as
// [menu.Draw] places it. It names each order the listing offers, with no mark and no label, and
// Favorites only below a rule while gofi keeps favorites.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the panel the menu hangs in, including its border.
//   - picker: the column of the sort picker in the panel's top border.
//   - names: the menu's entries, in order, Favorites only last when the menu offers it.
//   - sorts: the menu, with its cursor.
//   - pal: the styles to draw with.
func drawSortMenu(
	cv *canvas.Canvas, panel *layout.Rect, picker int, names []string, sorts *sortMenu, pal *style.Palette,
) {
	plain := pal.Style(theme.Text, theme.Surface, false)
	rows := make([]menu.Row, 0, len(names))

	for _, name := range names {
		rows = append(rows, menu.Row{
			Mark: "", Name: name, Label: "", MarkStyle: plain, NameStyle: plain, LabelStyle: plain,
		})
	}

	rule := 0
	if len(names) > 1 && names[len(names)-1] == favoritesOnlyCopy {
		rule = len(names) - 1
	}

	geometry := menu.Layout{
		BoxTag: menuBoxZone{}, ItemTag: menuItem,
		Rows: rows, Cursor: sorts.cursor, Inset: menu.PlainInset, Chrome: menu.PlainChrome, End: 0, LabelCells: 0,
		Rule: rule,
	}

	menu.Draw(cv, panel, picker, &geometry, pal)
}

// menuRowOf returns how an entry shows away from the cursor, on the menu's surface.
//
// Parameters:
//   - entry: the source.
//   - pal: the styles to draw with.
//
// Returns:
//   - menu.Row: the entry's texts and styles.
func menuRowOf(entry *menuEntry, pal *style.Palette) menu.Row {
	look := lookOf(entry.status)
	label, labelTone := menuLabel(entry, &look)

	return menu.Row{
		Mark:       look.mark,
		Name:       entry.name,
		Label:      label,
		MarkStyle:  pal.Style(look.tone, theme.Surface, false),
		NameStyle:  pal.Style(theme.Text, theme.Surface, false),
		LabelStyle: pal.Style(labelTone, theme.Surface, false),
	}
}

// menuLabel returns what follows a source's name in the menu: the status word of a server that
// needs attention, or else the count once it is known.
//
// Parameters:
//   - entry: the source.
//   - look: how the source's status shows.
//
// Returns:
//   - string: the label, or "" when there is nothing to say.
//   - theme.Token: the label's color.
func menuLabel(entry *menuEntry, look *statusLook) (string, theme.Token) {
	switch {
	case look.word != "":
		return look.word, look.tone
	case entry.counted:
		return format.Thousands(entry.count), theme.TextDim
	default:
		return "", theme.TextDim
	}
}

// lookOf returns how a status shows: a dot in the success color when connected, a dim dot when
// not checked yet, a triangle and sign in in the warning color, and a cross and offline in the
// error color.
//
// Parameters:
//   - status: the status.
//
// Returns:
//   - statusLook: the mark, the word and their color.
func lookOf(status Status) statusLook {
	switch status {
	case StatusConnected:
		return statusLook{mark: style.GlyphStatus, word: "", tone: theme.Success}
	case StatusSignIn:
		return statusLook{mark: style.GlyphSignIn, word: signInCopy, tone: theme.Warning}
	case StatusOffline:
		return statusLook{mark: style.GlyphFailed, word: offlineCopy, tone: theme.Error}
	default:
		// A server not checked yet gets the dim dot.
		return statusLook{mark: style.GlyphStatus, word: "", tone: theme.TextDim}
	}
}
