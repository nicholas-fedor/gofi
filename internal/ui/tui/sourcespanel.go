// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// cardButton is one button a card shows, and where.
type cardButton struct {
	// label is the button's label, such as Test.
	label string
	// place is where the button shows.
	place rect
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
	// the status: the corner, a rule cell and a space before the name, the space, rule cell
	// and space before the kind, the space after it, one cell of rule, and the space before
	// the status, then the space, rule cell and corner after it.
	cardTitleChrome = 12
)

// drawSourcesPanel draws the Sources panel: the number of sources and the add source button in
// its top border, the view keys on its first row, then one card per source, the focused one in
// the focus colors, which it keeps while the panel has no focus. Cards that do not fit page with
// the cursor, and the bottom border then shows the cards in view. While the remove dialog is
// open, it shows over the cards and the panel loses its focus colors. A click on a card focuses
// it, a double-click presses the button enter presses, a click on a button presses it, and
// a click on Add source asks to add one.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - state: the view.
//   - pal: the styles to draw with.
func drawSourcesPanel(cv *canvas.Canvas, area *rect, state *sourcesState, pal *palette) {
	cards := state.cards()
	count := len(cards)
	cursor := max(min(state.cursor, count-1), 0)
	first, footer := 0, ""

	visible := (area.height - borderCells) / cardStride
	if visible > 0 && count > visible {
		first = cursor / visible * visible
		footer = rangeText(first, visible, count, thousands(count))
	}

	menus := addButton(pal)
	inside := drawPanel(cv, area, &panelSpec{
		title: sourcesTitle, count: thousands(count) + " " + configuredCopy, footer: footer,
		background: theme.Background, toolbar: nil, menus: menus, countCells: 0, dashes: 0,
		focused: state.removing == "",
	}, pal)

	cv.Mark(menusCol(area, menus), area.row, menusWidth(menus), 1, addSourceZone{})
	drawSourcesKeys(cv, &inside, pal)

	// The focused card is the panel's cursor, which keeps its look while the panel has no focus.
	sharp := *pal

	sharp.blurred = false

	for i := first; i < min(first+visible, count); i++ {
		box := rect{
			col: inside.col, row: inside.row + 1 + (i-first)*cardStride, width: inside.width - cardGap,
			height: cardHeight,
		}

		cv.Mark(box.col, box.row, box.width, box.height, sourceCardZone{index: i})

		for _, button := range drawCard(cv, &box, &cards[i], &sharp) {
			cv.Mark(button.place.col, button.place.row, button.place.width, button.place.height,
				cardButtonZone{index: i, label: button.label})
		}
	}

	at := slices.IndexFunc(state.lineup.list, func(src Source) bool { return src.Key == state.removing })
	if state.removing == "" || at < 0 {
		return
	}

	drawConfirm(cv, area, &confirmDialog{
		title:  removeCopy + " " + cards[at].name,
		action: removeCopy,
		lines: []segment{
			{style: pal.style(theme.TextMuted, theme.Surface, false), text: cards[at].details},
			{style: pal.style(theme.TextDim, theme.Surface, false), text: credentialsLine(&cards[at])},
		},
	}, pal)
}

// drawSourcesKeys draws the view keys on the panel's first row in text-dim, ending a cell before
// the panel's right border, as Browse places its keys. A panel too narrow for them leaves them out.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - pal: the styles to draw with.
func drawSourcesKeys(cv *canvas.Canvas, inside *rect, pal *palette) {
	keys := strings.Join(sourcesKeys(), separator)
	start := inside.col + inside.width - 1 - canvas.Width(keys)

	if start > inside.col {
		cv.Text(start, inside.row, keys, pal.style(theme.TextDim, theme.Background, false), -1)
	}
}

// sourcesKeys returns the view keys the Sources panel's key line names, in its order.
//
// Returns:
//   - []string: each key and what it does, such as n add.
func sourcesKeys() []string {
	return []string{
		addSourceKey + " add", editSourceKey + " edit", testSourceKey + " test", inSearchKey + " in search",
		removeSourceKey + " remove",
	}
}

// drawCard draws one source's card: its name, kind and status in the top border, its details
// on the first row, and where its credentials are kept on the second, with its buttons at the
// right, each on the input fill with dialogButtonGap cells between them. A name too long for the
// border is cut short.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: where the card goes, including its border.
//   - card: the card.
//   - pal: the styles to draw with.
//
// Returns:
//   - []cardButton: where the card's buttons show, right to left, or none.
func drawCard(cv *canvas.Canvas, box *rect, card *sourceCard, pal *palette) []cardButton {
	status := card.status.mark + " " + card.status.word
	room := box.width - cardTitleChrome - canvas.Width(card.kind) - canvas.Width(status)
	name := canvas.Fit(card.name, max(room, 1))

	drawPanel(cv, box, &panelSpec{
		title: name, count: "", footer: "", toolbar: nil,
		menus:      []segment{{style: pal.style(card.status.tone, theme.Background, true), text: status}},
		background: theme.Background, countCells: 0, dashes: 0, focused: card.focused,
	}, pal)

	edge := pal.border
	if card.focused {
		edge = pal.style(theme.BorderFocus, theme.Background, false)
	} else {
		// A card away from the focus keeps its name in the body text, brighter than the muted
		// title of a panel without focus, as the Sources board draws it.
		cv.Text(box.col+margin+1, box.row, name, pal.title, -1)
	}

	// The kind follows the name after a rule cell, where the toolbar of a panel would start.
	col := box.col + margin + 1 + canvas.Width(name) + 1
	cv.Text(col, box.row, glyphRule+" ", edge, -1)

	col += kindInset + cv.Text(col+kindInset, box.row, card.kind, pal.dim, -1)
	cv.Text(col, box.row, " ", pal.base, 1)

	textCol, end := box.col+cardInset, box.col+box.width-cardInset
	cv.Text(textCol, box.row+cardDetailsRow, canvas.Fit(card.details, end-textCol), pal.muted, end-textCol)

	shown := make([]cardButton, 0, len(card.buttons))

	for i, label := range slices.Backward(card.buttons) {
		if i < len(card.buttons)-1 {
			end -= dialogButtonGap - 1
		}

		button := " " + label + " "
		start := end - canvas.Width(button)

		cv.Text(start, box.row+cardCredentialsRow, button, pal.style(theme.Text, theme.SurfaceAlt, false), -1)

		place := rect{col: start, row: box.row + cardCredentialsRow, width: canvas.Width(button), height: 1}

		shown = append(shown, cardButton{label: label, place: place})
		end = start - 1
	}

	line := canvas.Fit(credentialsLine(card), end-textCol)
	cv.Text(textCol, box.row+cardCredentialsRow, line, pal.dim, end-textCol)

	return shown
}

// credentialsLine returns the second row of a card: where the credentials are kept.
//
// Parameters:
//   - card: the card.
//
// Returns:
//   - string: the row, which names no place while it is not known.
func credentialsLine(card *sourceCard) string {
	if card.stored == "" {
		return credentialsCopy
	}

	return credentialsCopy + " " + card.stored
}
