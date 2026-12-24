// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package card

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Card is one card of the Sources view as it is drawn.
type Card struct {
	// Status is the mark and word at the right of the top border.
	Status sourcecard.Badge
	// Name is the source's name, at the left of the top border.
	Name string
	// Kind names the kind of source after the name, such as files or Subsonic.
	Kind string
	// Details is the first row, with the folders or the address and user, the albums, and whether
	// the source is in search.
	Details string
	// Stored names where the source's credentials are kept, with no text while it is not known.
	Stored Part
	// Tool are the parts that name a tool the source plays with and how it is, such as yt-dlp and
	// its version, or none. They follow the credentials.
	Tool []Part
	// Buttons are the buttons at the right of the second row, from the left, such as Test, Edit,
	// and Remove.
	Buttons []string
	// Focused draws the card in the focus colors.
	Focused bool
}

// Part is a piece of a card's second row in one color.
type Part struct {
	// Text is the text, with the spaces around it.
	Text string
	// Tone is the color it is drawn in.
	Tone theme.Token
}

// Button is one button a card shows, and where.
type Button struct {
	// Label is the button's label, such as Test.
	Label string
	// Place is where the button shows.
	Place layout.Rect
}

// Card layout, from the Sources board.
const (
	// Height is how many rows a card takes, which are its two borders and two rows of text.
	Height = 4
	// Stride is how many rows each card takes in the panel, with the blank row before it.
	Stride = Height + 1
	// Gap is how many blank columns the panel keeps right of the cards.
	Gap = 1
	// inset is how far a card's text starts from its left edge and its button ends from its right
	// edge. It covers the border and a space.
	inset = 2
	// cardDetailsRow is the row of a card's details, below its top border.
	cardDetailsRow = 1
	// cardCredentialsRow is the row of a card's credentials and button.
	cardCredentialsRow = 2
	// kindInset is how far the kind starts from the end of the name. It covers the rule cell after
	// the name and a space.
	kindInset = 2
	// cardTitleChrome is how many cells of the top border are outside the name, the kind, and the
	// status:
	//   - the corner, a rule cell, and a space before the name.
	//   - the space, rule cell, and space before the kind.
	//   - the space after the kind, one cell of rule, and the space before the status.
	//   - the space, rule cell, and corner after the status.
	cardTitleChrome = 12
)

// credentialsCopy starts the second row of a card.
const credentialsCopy = "Credentials "

// Draw draws one source's card.
//
// Its name, kind, and status go in the top border, its details on the first row, and where its
// credentials are kept on the second row, with its tool after them and its buttons at the right. Each
// button is on the input fill, with [box.ButtonGap] cells between them. A name too long for the
// border is cut short.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: where the card goes, including its border.
//   - item: the card.
//   - pal: the styles to draw with.
//
// Returns:
//   - []Button: where the card's buttons show, right to left, or none.
func Draw(cv *canvas.Canvas, rect *layout.Rect, item *Card, pal *style.Palette) []Button {
	status := item.Status.Mark + " " + item.Status.Word
	room := rect.Width - cardTitleChrome - canvas.Width(item.Kind) - canvas.Width(status)
	name := canvas.Fit(item.Name, max(room, 1))

	style.DrawPanel(cv, rect, &style.Panel{
		Title: name, Count: "", Picked: "", Footer: "", Toolbar: nil,
		Menus:      []style.Segment{{Style: pal.Style(item.Status.Tone, theme.Background, true), Text: status}},
		Background: theme.Background, CountCells: 0, Dashes: 0, Focused: item.Focused,
	}, pal)

	edge := pal.Border
	if item.Focused {
		edge = pal.Style(theme.BorderFocus, theme.Background, false)
	} else {
		// A card away from the focus keeps its name in the body text. That is brighter than the
		// muted title of a panel without focus.
		cv.Text(rect.Col+layout.Margin+1, rect.Row, name, pal.Title, -1)
	}

	// The kind follows the name after a rule cell, where the toolbar of a panel would start.
	col := rect.Col + layout.Margin + 1 + canvas.Width(name) + 1
	cv.Text(col, rect.Row, style.GlyphRule+" ", edge, -1)

	col += kindInset + cv.Text(col+kindInset, rect.Row, item.Kind, pal.Dim, -1)
	cv.Text(col, rect.Row, " ", pal.Base, 1)

	textCol, end := rect.Col+inset, rect.Col+rect.Width-inset
	cv.Text(textCol, rect.Row+cardDetailsRow, canvas.Fit(item.Details, end-textCol), pal.Muted, end-textCol)

	shown := make([]Button, 0, len(item.Buttons))

	for i, label := range slices.Backward(item.Buttons) {
		if i < len(item.Buttons)-1 {
			end -= box.ButtonGap - 1
		}

		button := " " + label + " "
		start := end - canvas.Width(button)

		cv.Text(start, rect.Row+cardCredentialsRow, button, pal.Style(theme.Text, theme.SurfaceAlt, false), -1)

		place := layout.Rect{Col: start, Row: rect.Row + cardCredentialsRow, Width: canvas.Width(button), Height: 1}

		shown = append(shown, Button{Label: label, Place: place})
		end = start - 1
	}

	for _, part := range secondRow(item, end-textCol) {
		text, tone := canvas.Fit(part.Text, end-textCol), pal.Style(part.Tone, theme.Background, false)

		textCol += cv.Text(textCol, rect.Row+cardCredentialsRow, text, tone, -1)
	}

	return shown
}

// CredentialsLine returns the words that say where a card's credentials are kept.
//
// Parameters:
//   - item: the card.
//
// Returns:
//   - string: the words, without the place while it is not known.
func CredentialsLine(item *Card) string {
	return strings.TrimSpace(credentialsCopy + item.Stored.Text)
}

// secondRow returns what a card's second row shows. That is where the credentials are kept, and the
// tool after them. In a card too narrow for both, a tool that fits alone takes the row, since its
// state shows nowhere else in the view.
//
// Parameters:
//   - item: the card.
//   - room: how many cells the row has left of the buttons.
//
// Returns:
//   - []Part: the row, from the left.
func secondRow(item *Card, room int) []Part {
	stored := []Part{{Text: credentialsCopy, Tone: theme.TextDim}, item.Stored}
	if len(item.Tool) == 0 {
		return stored
	}

	both := slices.Concat(stored, []Part{{Text: style.Separator, Tone: theme.TextDim}}, item.Tool)

	switch {
	case width(both) <= room:
		return both
	case width(item.Tool) <= room:
		return item.Tool
	default:
		return stored
	}
}

// width returns how many cells parts take.
//
// Parameters:
//   - parts: the parts.
//
// Returns:
//   - int: the cells.
func width(parts []Part) int {
	cells := 0
	for _, part := range parts {
		cells += canvas.Width(part.Text)
	}

	return cells
}
