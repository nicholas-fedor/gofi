// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Layout of the Link Plex dialog, from its board.
const (
	// plexWidth is the dialog's width, borders included.
	plexWidth = 56
	// plexHeight is the dialog's height while the code shows, borders included.
	plexHeight = 14
	// plexCodeRow is the row of the top border of the code's box.
	plexCodeRow = 4
	// plexStatusRow is the row of the status line while the code shows.
	plexStatusRow = 8
	// plexChoicesRow is the row of the first server while the servers show.
	plexChoicesRow = 4
	// glyphChosen marks the server chosen.
	glyphChosen = "●"
	// glyphNotChosen marks the other servers.
	glyphNotChosen = "○"
)

// click focuses the control at a place in the focus order and presses it, as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *plexDialog) click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= d.focus.count {
		return nil, false
	}

	d.focus.at = at

	return d.press()
}

// gaps returns the dialog's blank rows in the order a short area leaves them out: one of the two
// above the buttons, the one below the top border, the one below the link line, the other above
// the buttons, the rows between the code or the servers and the status line, and the one below
// the buttons.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *plexDialog) gaps() []int {
	status, above := plexStatusRow, plexCodeRow+codeBoxRows

	if d.phase == plexChoosing {
		status = max(plexStatusRow, plexChoicesRow+len(d.choices)+1)
		above = plexChoicesRow + len(d.choices)
	}

	buttons := status + statusToButtons
	gaps := []int{buttons - 1, 1, formTop + 1, status + 1}

	for row := above; row < status; row++ {
		gaps = append(gaps, row)
	}

	return append(gaps, buttons+1)
}

// draw draws the dialog in the middle of area: the line that names the link page, the code in
// its box with the status line and its countdown, and Copy link and Cancel. While the servers
// show, it lists them to choose from, with Cancel and Add source.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *plexDialog) draw(cv *canvas.Canvas, area *rect, pal *palette) {
	if d.phase == plexChoosing {
		d.drawChoices(cv, area, pal)

		return
	}

	box := drawFlowDialog(cv, area, plexTitle, plexWidth, plexHeight, pal)
	col, width := box.col+dialogInset, box.width-dialogInsets
	text := pal.style(theme.Text, theme.Surface, false)

	link := pal.style(theme.Accent, theme.Surface, true)

	link.Underline = true

	at := col + cv.Text(col, box.row+formTop, plexOpenCopy, text, width)

	at += cv.Text(at, box.row+formTop, plexLinkCopy, link, -1)
	cv.Text(at, box.row+formTop, plexEnterCopy, text, max(col+width-at, 0))

	if d.link != nil && d.phase != plexFailed {
		drawCodeBox(cv, &box, box.row+plexCodeRow, d.link.Code(), pal)
	}

	status := d.status
	if d.phase == plexWaiting {
		status = d.waitingStatus()
	}

	drawStatus(cv, col, box.row+plexStatusRow, width, &status, pal)
	drawButtonRow(cv, &rect{col: col, row: box.row + plexStatusRow + statusToButtons, width: width, height: 1},
		[]button{{
			tag: formZone{index: plexCopyControl}, label: copyLinkCopy, kind: buttonSecondary,
			focused: d.focus.at == plexCopyControl,
		}},
		[]button{{
			tag: formZone{index: plexCancelControl}, label: cancelCopy, kind: buttonPlain,
			focused: d.focus.at == plexCancelControl,
		}}, pal)
}

// drawChoices draws the account's servers to choose from, the chosen one marked, with Cancel
// and Add source below.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *plexDialog) drawChoices(cv *canvas.Canvas, area *rect, pal *palette) {
	statusRow := max(plexStatusRow, plexChoicesRow+len(d.choices)+1)
	box := drawFlowDialog(cv, area, plexTitle, plexWidth, statusRow+statusToButtons+buttonsToBottom+1, pal)
	col, width := box.col+dialogInset, box.width-dialogInsets

	cv.Text(col, box.row+formTop, chooseServerCopy, pal.style(theme.Text, theme.Surface, false), width)

	for i := range d.choices {
		mark := glyphNotChosen
		if i == d.choice {
			mark = glyphChosen
		}

		style := pal.style(theme.Text, theme.Surface, true)

		style.Underline = d.focus.at == i

		row := box.row + plexChoicesRow + i
		cv.Text(col, row, mark, pal.style(theme.Accent, theme.Surface, false), 1)
		cv.Text(col+borderCells, row, canvas.Fit(d.choices[i].Name, width-borderCells), style, width-borderCells)
		cv.Mark(col, row, width, 1, formZone{index: i})
	}

	drawStatus(cv, col, box.row+statusRow, width, &d.status, pal)
	drawButtonRow(cv, &rect{col: col, row: box.row + statusRow + statusToButtons, width: width, height: 1}, nil,
		[]button{
			{
				tag: formZone{index: len(d.choices)}, label: cancelCopy, kind: buttonPlain,
				focused: d.focus.at == len(d.choices),
			},
			{
				tag: formZone{index: len(d.choices) + 1}, label: addSourceCopy, kind: buttonPrimary,
				focused: d.focus.at == len(d.choices)+1,
			},
		}, pal)
}

// waitingStatus returns the status line while the code waits for approval: how long it stays
// valid, counted down with the dialog's clock, when plex.tv said.
//
// Returns:
//   - flowStatus: the status line, such as "Waiting for approval · expires in 14:32".
func (d *plexDialog) waitingStatus() flowStatus {
	if d.expires.IsZero() {
		return flowStatus{text: plexWaitingCopy, tone: toneBusy}
	}

	return flowStatus{
		text: plexWaitingCopy + separator + plexExpiresCopy + countdown(d.expires.Sub(d.now())), tone: toneBusy,
	}
}
