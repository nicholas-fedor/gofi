// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// cardButton is one button a card shows, and where.
type cardButton struct {
	// label is the button's label, such as Test.
	label string
	// place is where the button shows.
	place layout.Rect
}

// Look is what the caller adds to the Sources panel: the tags of the zones it owns.
type Look struct {
	// Zones holds the tags of the zones the caller owns.
	Zones *Zones
}

// Zones holds the tags of the zones the caller owns that the Sources panel marks.
type Zones struct {
	// AddSource is the tag of the panel's Add source button, which asks for the add source menu
	// as the sidebar's Add source row does.
	AddSource any
	// MenuBox is the tag of the add source menu's box.
	MenuBox any
	// MenuItem returns the tag of the add source menu's entry at an index.
	MenuItem func(index int) any
}

// Card layout, from the Sources board.
const (
	// cardHeight is how many rows a card takes: its two borders and two rows of text.
	cardHeight = 4
	// cardStride is how many rows each card takes in the panel: the card and the blank row
	// before it.
	cardStride = cardHeight + 1
	// cardGap is how many blank columns the panel keeps right of the cards.
	cardGap = 1
	// cardInset is how far a card's text starts from its left edge and its button ends from
	// its right edge: the border and a space.
	cardInset = 2
	// cardDetailsRow is the row of a card's details, below its top border.
	cardDetailsRow = 1
	// cardCredentialsRow is the row of a card's credentials and button.
	cardCredentialsRow = 2
	// kindInset is how far the kind starts from the rule cell after the name: the rule cell
	// and a space.
	kindInset = 2
	// cardTitleChrome is how many cells of the top border hold neither the name, the kind nor
	// the status:
	//   - the corner, a rule cell and a space before the name.
	//   - the space, rule cell and space before the kind.
	//   - the space after the kind, one cell of rule and the space before the status.
	//   - the space, rule cell and corner after the status.
	cardTitleChrome = 12
)

// Draw draws the Sources panel. Its top border shows the number of sources and the add source
// button. Its first row shows the view keys. Then it draws one card per source, the focused one
// in the focus colors, which it keeps while the panel has no focus. Cards that do not fit page
// with the cursor, and the bottom border then shows the cards in view. While the remove dialog is
// open, it shows over the cards and the panel loses its focus colors. The open add source menu
// hangs under the add source button, over everything else. The panel takes these clicks:
//   - a click on a card focuses it.
//   - a double-click presses the button enter presses.
//   - a click on a button presses it.
//   - a click on Add source asks to add one.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - state: the view.
//   - look: the tags of the zones the caller owns.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, area *layout.Rect, state *State, look *Look, pal *style.Palette) {
	cards := state.cards()
	count := len(cards)
	cursor := max(min(state.cursor, count-1), 0)
	first, footer := 0, ""

	visible := (area.Height - style.BorderCells) / cardStride
	if visible > 0 && count > visible {
		first = cursor / visible * visible
		footer = paging.RangeText(first, visible, count, format.Thousands(count))
	}

	menus := addButton(pal)
	inside := style.DrawPanel(cv, area, &style.Panel{
		Title: sourcesTitle, Count: format.Thousands(count) + " " + configuredCopy, Footer: footer,
		Background: theme.Background, Toolbar: nil, Menus: menus, CountCells: 0, Dashes: 0,
		Focused: state.removing == "",
	}, pal)

	cv.Mark(style.MenusCol(area, menus), area.Row, style.MenusWidth(menus), 1, look.Zones.AddSource)
	drawKeys(cv, &inside, pal)

	// The focused card is the panel's cursor, which keeps its look while the panel has no focus.
	sharp := *pal

	sharp.Blurred = false

	for i := first; i < min(first+visible, count); i++ {
		box := layout.Rect{
			Col: inside.Col, Row: inside.Row + 1 + (i-first)*cardStride, Width: inside.Width - cardGap,
			Height: cardHeight,
		}

		cv.Mark(box.Col, box.Row, box.Width, box.Height, CardZone{Index: i})

		for _, button := range drawCard(cv, &box, &cards[i], &sharp) {
			cv.Mark(button.place.Col, button.place.Row, button.place.Width, button.place.Height,
				ButtonZone{Label: button.label, Index: i})
		}
	}

	drawRemove(cv, area, state, cards, pal)
	drawAddMenu(cv, area, &state.adding, state.deps.Kinds, look.Zones, pal)
}

// drawRemove draws the remove dialog over the cards while it is open, with the source's details
// and where its credentials are kept.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel, including its border.
//   - state: the view.
//   - cards: the cards, in display order.
//   - pal: the styles to draw with.
func drawRemove(cv *canvas.Canvas, area *layout.Rect, state *State, cards []card, pal *style.Palette) {
	at := slices.IndexFunc(state.deps.Sources(), func(src sourcecard.Source) bool { return src.Key == state.removing })
	if state.removing == "" || at < 0 {
		return
	}

	dialog.DrawConfirm(cv, area, &dialog.Confirm{
		CancelTag: RemoveZone{Confirm: false}, ActionTag: RemoveZone{Confirm: true},
		Title:  dialog.RemoveCopy + " " + cards[at].name,
		Action: dialog.RemoveCopy,
		Lines: []style.Segment{
			{Style: pal.Style(theme.TextMuted, theme.Surface, false), Text: cards[at].details},
			{Style: pal.Style(theme.TextDim, theme.Surface, false), Text: credentialsLine(&cards[at])},
		},
	}, pal)
}

// drawKeys draws the view keys on the panel's first row in text-dim. They end a cell before the
// panel's right border, as Browse places its keys. A panel too narrow for them leaves them out.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - pal: the styles to draw with.
func drawKeys(cv *canvas.Canvas, inside *layout.Rect, pal *style.Palette) {
	keys := strings.Join(viewKeys(), style.Separator)
	start := inside.Col + inside.Width - 1 - canvas.Width(keys)

	if start > inside.Col {
		cv.Text(start, inside.Row, keys, pal.Style(theme.TextDim, theme.Background, false), -1)
	}
}

// viewKeys returns the view keys the Sources panel's key line names, in its order.
//
// Returns:
//   - []string: each key and what it does, such as n add.
func viewKeys() []string {
	entries := keyEntries()
	keys := make([]string, 0, len(entries))

	for _, entry := range entries {
		keys = append(keys, entry.Caps+" "+entry.Text)
	}

	return keys
}

// drawCard draws one source's card. Its name, kind and status go in the top border. Its details
// go on the first row. Where its credentials are kept goes on the second row, with its buttons
// at the right. Each button is on the input fill, with [dialog.ButtonGap] cells between them. A
// name too long for the border is cut short.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: where the card goes, including its border.
//   - item: the card.
//   - pal: the styles to draw with.
//
// Returns:
//   - []cardButton: where the card's buttons show, right to left, or none.
func drawCard(cv *canvas.Canvas, box *layout.Rect, item *card, pal *style.Palette) []cardButton {
	status := item.status.Mark + " " + item.status.Word
	room := box.Width - cardTitleChrome - canvas.Width(item.kind) - canvas.Width(status)
	name := canvas.Fit(item.name, max(room, 1))

	style.DrawPanel(cv, box, &style.Panel{
		Title: name, Count: "", Footer: "", Toolbar: nil,
		Menus:      []style.Segment{{Style: pal.Style(item.status.Tone, theme.Background, true), Text: status}},
		Background: theme.Background, CountCells: 0, Dashes: 0, Focused: item.focused,
	}, pal)

	edge := pal.Border
	if item.focused {
		edge = pal.Style(theme.BorderFocus, theme.Background, false)
	} else {
		// A card away from the focus keeps its name in the body text, as the Sources board draws
		// it. That is brighter than the muted title of a panel without focus.
		cv.Text(box.Col+layout.Margin+1, box.Row, name, pal.Title, -1)
	}

	// The kind follows the name after a rule cell, where the toolbar of a panel would start.
	col := box.Col + layout.Margin + 1 + canvas.Width(name) + 1
	cv.Text(col, box.Row, style.GlyphRule+" ", edge, -1)

	col += kindInset + cv.Text(col+kindInset, box.Row, item.kind, pal.Dim, -1)
	cv.Text(col, box.Row, " ", pal.Base, 1)

	textCol, end := box.Col+cardInset, box.Col+box.Width-cardInset
	cv.Text(textCol, box.Row+cardDetailsRow, canvas.Fit(item.details, end-textCol), pal.Muted, end-textCol)

	shown := make([]cardButton, 0, len(item.buttons))

	for i, label := range slices.Backward(item.buttons) {
		if i < len(item.buttons)-1 {
			end -= dialog.ButtonGap - 1
		}

		button := " " + label + " "
		start := end - canvas.Width(button)

		cv.Text(start, box.Row+cardCredentialsRow, button, pal.Style(theme.Text, theme.SurfaceAlt, false), -1)

		place := layout.Rect{Col: start, Row: box.Row + cardCredentialsRow, Width: canvas.Width(button), Height: 1}

		shown = append(shown, cardButton{label: label, place: place})
		end = start - 1
	}

	line := canvas.Fit(credentialsLine(item), end-textCol)
	cv.Text(textCol, box.Row+cardCredentialsRow, line, pal.Dim, end-textCol)

	return shown
}

// credentialsLine returns the second row of a card: where the credentials are kept.
//
// Parameters:
//   - item: the card.
//
// Returns:
//   - string: the row, which names no place while it is not known.
func credentialsLine(item *card) string {
	if item.stored == "" {
		return credentialsCopy
	}

	return credentialsCopy + " " + item.stored
}
