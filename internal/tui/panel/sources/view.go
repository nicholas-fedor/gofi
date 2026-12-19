// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/sources/card"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Title names the Sources view in its panel's top border, the tab strip, the sidebar and the
// breadcrumb.
const Title = "Sources"

// Draw draws the Sources panel. Its top border shows the number of sources and the add source
// button. Its first row shows the view keys. Then it draws one card per source, the focused one
// in the focus colors, which it keeps while the panel has no focus. Cards that do not fit page
// with the cursor, unless a scrollbar or the wheel moved them. The bottom border then shows the
// cards in view, and a scrollbar shows in the last column. While the remove dialog is
// open, it shows over the cards and the panel loses its focus colors. The open add source menu
// is drawn under the add source button, over everything else. The panel takes these clicks:
//   - a click on a card focuses it.
//   - a double-click presses the button enter presses.
//   - a click on a button presses it.
//   - a click on Add source asks to add one.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: unused, as the cards show no playback.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, _ *view.Frame, pal *style.Palette) {
	state := s
	cards := state.cards()
	count := len(cards)
	visible := cardsIn(area)
	first, footer := state.top(visible, count), ""

	if visible > 0 && count > visible {
		footer = paging.RangeText(first, visible, count, format.Thousands(count))
	}

	menus := addButton(pal)
	inside := style.DrawPanel(cv, area, &style.Panel{
		Title: Title, Count: format.Thousands(count) + " " + configuredCopy, Picked: "", Footer: footer,
		Background: theme.Background, Toolbar: nil, Menus: menus, CountCells: 0, Dashes: 0,
		Focused: state.removing == "",
	}, pal)

	cv.MarkHover(style.MenusCol(area, menus), area.Row, style.MenusWidth(menus), 1, addZone{})
	drawKeys(cv, &inside, pal)

	// The focused card is the panel's cursor, which keeps its look while the panel has no focus.
	sharp := *pal

	sharp.Blurred = false

	for i := first; i < min(first+visible, count); i++ {
		rect := layout.Rect{
			Col: inside.Col, Row: inside.Row + 1 + (i-first)*card.Stride, Width: inside.Width - card.Gap,
			Height: card.Height,
		}

		cv.MarkHover(rect.Col, rect.Row, rect.Width, rect.Height, cardZone{Index: i})

		for _, button := range card.Draw(cv, &rect, &cards[i], &sharp) {
			cv.MarkHover(button.Place.Col, button.Place.Row, button.Place.Width, button.Place.Height,
				buttonZone{Label: button.Label, Index: i})
		}
	}

	// The bar measures the cards in rows, so it moves as other lists' bars do.
	track := scrollbar.Column(&inside)

	track.Row, track.Height = track.Row+1, track.Height-1

	scrollbar.Draw(cv, &scrollbar.Bar{
		ID: cardsBar{}, Track: track, First: first * card.Stride, Visible: visible * card.Stride,
		Total: count * card.Stride, Focused: state.removing == "" && !pal.Blurred,
	}, pal)

	drawRemove(cv, area, state, cards, pal)
	drawAddMenu(cv, area, &state.adding, state.deps.Kinds, pal)
}

// top returns the first card the panel shows. Cards that fit all show from the first. Otherwise
// the cards show from where a scrollbar or the wheel moved them, within the cards there are, or
// from the start of the cursor's page.
//
// Parameters:
//   - visible: how many cards fit.
//   - count: how many cards there are.
//
// Returns:
//   - int: the first card shown.
func (s *State) top(visible, count int) int {
	switch {
	case visible <= 0 || count <= visible:
		return 0
	case s.free:
		return max(min(s.first, count-visible), 0)
	default:
		return max(min(s.cursor, count-1), 0) / visible * visible
	}
}

// cardsIn returns how many cards fit in a panel.
//
// Parameters:
//   - area: the panel, border included.
//
// Returns:
//   - int: the number of cards.
func cardsIn(area *layout.Rect) int {
	return (area.Height - style.BorderCells) / card.Stride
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
func drawRemove(cv *canvas.Canvas, area *layout.Rect, state *State, cards []card.Card, pal *style.Palette) {
	listed := state.deps.Lineup.Sources()
	at := slices.IndexFunc(listed, func(src sourcecard.Source) bool { return src.Key == state.removing })

	if state.removing == "" || at < 0 {
		return
	}

	box.DrawConfirm(cv, area, &box.Confirm{
		CancelTag: removeZone{Confirm: false}, ActionTag: removeZone{Confirm: true},
		Title:  box.RemoveCopy + " " + cards[at].Name,
		Action: box.RemoveCopy,
		Lines: []style.Segment{
			{Style: pal.Style(theme.TextMuted, theme.Surface, false), Text: cards[at].Details},
			{Style: pal.Style(theme.TextDim, theme.Surface, false), Text: card.CredentialsLine(&cards[at])},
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
