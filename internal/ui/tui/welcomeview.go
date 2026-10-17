// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Welcome dialog layout and copy, from the first run board.
const (
	// welcomeTitle is the dialog's title.
	welcomeTitle = "Welcome to gofi"
	// welcomeCrumb names the first run in the breadcrumb.
	welcomeCrumb = "Welcome"
	// welcomeIntro is the line above the steps.
	welcomeIntro = "Let’s find your music. You can change this later."
	// foldersStep heads the music folders.
	foldersStep = "Music folders"
	// serversStep heads the server buttons.
	serversStep = "Servers (optional)"
	// addFolderCopy is the button that adds a folder.
	addFolderCopy = "+ add folder"
	// skipCopy closes the dialog without keeping anything.
	skipCopy = "Skip"
	// startCopy keeps what the dialog picked.
	startCopy = "Start ▸"
	// noSourcesCopy stands in the sidebar for the sources while the first run shows none.
	noSourcesCopy = "none yet"
	// welcomeWidth is the dialog's width, borders included.
	welcomeWidth = 76
	// welcomeChrome is the dialog's height without its folders: the borders, the intro and the
	// steps with their blank rows, and the buttons with the blank rows around them.
	welcomeChrome = 17
	// welcomeIndent is how far the steps' contents start from the left border.
	welcomeIndent = 7
	// welcomeButtonsInset is how far Start ends from the right edge of the dialog.
	welcomeButtonsInset = 7
	// folderWidth is the width of a folder field.
	folderWidth = 44
	// folderStride is the rows each folder takes: its field and the row below.
	folderStride = 2
	// addFolderGap is the space between the last folder and add folder.
	addFolderGap = 2
	// welcomeButtonGap is the space between the server buttons, and between the appearances.
	welcomeButtonGap = 1
	// pickerGap is the space between the theme picker and the appearances.
	pickerGap = 3
	// introRow is the row of the intro, below the top border and a blank row.
	introRow = 2
	// foldersRow is the row of the music folders step.
	foldersRow = 4
	// stepGap is how far each step heading sits below the end of the step before it: the blank
	// row between them and one more.
	stepGap = 2
	// stepServers is the number of the servers step.
	stepServers = 2
	// stepTheme is the number of the theme step.
	stepTheme = 3
	// navidromeName names the Navidrome button's server.
	navidromeName = "Navidrome"
)

// click focuses the control at a place in the focus order, and presses it when it is not a
// folder, as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - welcomeAction: what the press asks of the model.
func (w *welcomeState) click(at int) (tea.Cmd, welcomeAction) {
	if at < 0 || at >= len(w.controls()) {
		return nil, welcomeStays
	}

	w.focus.At = at
	if w.folder() != nil {
		return nil, welcomeStays
	}

	return w.press()
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out: one of the two
// above Skip and Start, the one below the top border, the ones after the intro, the count and
// the server buttons, the other above Skip and Start, and the one below them.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (w *welcomeState) Gaps() []int {
	// The rows of the count, the server buttons, the theme row and Skip and Start, as draw lays
	// them out below the folders.
	count := foldersRow + 1 + folderStride*len(w.folders)
	servers := count + stepGap + 1
	themes := servers + stepGap + 1
	buttons := welcomeChrome + folderStride*len(w.folders) - 1 - dialog.ButtonsUp

	return []int{buttons - 1, 1, introRow + 1, count + 1, servers + 1, themes + 1, buttons + 1}
}

// Draw draws the Welcome dialog in the middle of area: the intro, the music folders with the
// count of their audio files, the server buttons, the theme picker with its appearances, and
// Skip and Start at the bottom right. A click on a folder focuses it, and a click on another
// control presses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (w *welcomeState) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, welcomeTitle, welcomeWidth, welcomeChrome+folderStride*len(w.folders), pal)
	col := box.Col + welcomeIndent
	focus := w.control()

	cv.Text(box.Col+dialog.Inset, box.Row+introRow, welcomeIntro, pal.Style(theme.Text, theme.Surface, false),
		box.Width-dialog.Insets)

	row := box.Row + foldersRow
	drawStep(cv, box.Col+dialog.Inset, row, 1, foldersStep, pal)

	for i := range w.folders {
		place := layout.Rect{Col: col, Row: row + 1 + i*folderStride, Width: folderWidth, Height: 1}
		form.DrawField(cv, &place, &form.Field{
			Tag: welcomeZone{index: i}, Input: &w.folders[i], Label: "", Focused: w.focus.At == i,
		}, pal)
	}

	row += 1 + folderStride*len(w.folders)

	paint := pal.Style(theme.Accent, theme.Surface, false)

	paint.Underline = focus == welcomeAddFolder

	added := cv.Text(col+folderWidth+addFolderGap, row-folderStride, addFolderCopy, paint, -1)
	cv.Mark(col+folderWidth+addFolderGap, row-folderStride, added, 1, w.zoneOf(welcomeAddFolder))
	cv.Text(col, row, w.count.countText(), pal.Style(theme.TextMuted, theme.Surface, false), -1)

	row += stepGap
	drawStep(cv, box.Col+dialog.Inset, row, stepServers, serversStep, pal)
	form.DrawButtons(cv, col, row+1, welcomeButtonGap, []form.Button{
		{
			Tag: w.zoneOf(welcomeJellyfin), Label: style.GlyphAdd + " " + jellyfinSourceName,
			Kind: form.ButtonSecondary, Focused: focus == welcomeJellyfin,
		},
		{
			Tag: w.zoneOf(welcomeNavidrome), Label: style.GlyphAdd + " " + navidromeName, Kind: form.ButtonSecondary,
			Focused: focus == welcomeNavidrome,
		},
		{
			Tag: w.zoneOf(welcomePlex), Label: style.GlyphAdd + " " + plexSourceName, Kind: form.ButtonSecondary,
			Focused: focus == welcomePlex,
		},
		{
			Tag: w.zoneOf(welcomeRadio), Label: style.GlyphAdd + " " + tabRadio.title(), Kind: form.ButtonSecondary,
			Focused: focus == welcomeRadio,
		},
	}, pal)

	row += 1 + stepGap
	drawStep(cv, box.Col+dialog.Inset, row, stepTheme, themeTitle, pal)
	w.drawTheme(cv, col, row+1, focus, pal)

	end := box.Col + box.Width - welcomeButtonsInset
	start := end - form.ButtonWidth(startCopy)
	skip := start - dialog.ButtonGap - form.ButtonWidth(skipCopy)

	form.DrawButtons(cv, skip, box.Row+box.Height-1-dialog.ButtonsUp, dialog.ButtonGap, []form.Button{
		{Tag: w.zoneOf(welcomeSkip), Label: skipCopy, Kind: form.ButtonPlain, Focused: focus == welcomeSkip},
		{Tag: w.zoneOf(welcomeStart), Label: startCopy, Kind: form.ButtonPrimary, Focused: focus == welcomeStart},
	}, pal)
}

// drawTheme draws the theme row: the picked theme's name with the menu arrow, then Auto, Dark
// and Light, the picked appearance in the accent fill.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row.
//   - focus: the control in focus.
//   - pal: the styles to draw with.
func (w *welcomeState) drawTheme(cv *canvas.Canvas, col, row int, focus welcomeControl, pal *style.Palette) {
	name := w.pick.name
	if chosen, ok := w.resolver.resolve(w.pick); ok {
		name = chosen.Name
	}

	paint := pal.Style(theme.Accent, theme.Surface, true)

	paint.Underline = focus == welcomeTheme

	picker := cv.Text(col, row, name+style.MenuArrow, paint, -1)
	cv.Mark(col, row, picker, 1, w.zoneOf(welcomeTheme))

	col += picker + pickerGap

	segments := make([]form.Button, 0, len(appearanceModes()))

	for i, mode := range appearanceModes() {
		kind := form.ButtonSecondary
		if mode == w.pick.mode {
			kind = form.ButtonPrimary
		}

		control := welcomeAuto + welcomeControl(i)

		segments = append(segments, form.Button{
			Tag: w.zoneOf(control), Label: appearanceLabel(mode), Kind: kind, Focused: focus == control,
		})
	}

	form.DrawButtons(cv, col, row, welcomeButtonGap, segments, pal)
}

// zoneOf returns the zone of a control that is not a folder.
//
// Parameters:
//   - control: the control.
//
// Returns:
//   - welcomeZone: the zone, at the control's place in the focus order.
func (w *welcomeState) zoneOf(control welcomeControl) welcomeZone {
	return welcomeZone{index: slices.Index(w.controls(), control)}
}

// drawStep draws a step heading: its number in the accent fill, then its title in bold.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row.
//   - number: the step's number.
//   - title: the step's title.
//   - pal: the styles to draw with.
func drawStep(cv *canvas.Canvas, col, row, number int, title string, pal *style.Palette) {
	badge := " " + strconv.Itoa(number) + " "

	cv.Text(col, row, badge, pal.Style(theme.AccentFg, theme.Accent, true), -1)
	cv.Text(col+canvas.Width(badge)+1, row, title, pal.Style(theme.Text, theme.Surface, true), -1)
}
