// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"slices"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Welcome dialog layout and copy, from the first run board.
const (
	// title is the dialog's title.
	title = "Welcome to gofi"
	// intro is the line above the steps.
	intro = "Let’s find your music. You can change this later."
	// serversStep heads the server buttons.
	serversStep = "Servers (optional)"
	// addFolderCopy is the button that adds a folder.
	addFolderCopy = "+ add folder"
	// skipCopy closes the dialog without keeping anything.
	skipCopy = "Skip"
	// startCopy keeps what the dialog picked.
	startCopy = "Start ▸"
	// boxWidth is the dialog's width, borders included.
	boxWidth = 76
	// chrome is the dialog's height without its folders: the borders, the intro and the
	// steps with their blank rows, and the buttons with the blank rows around them.
	chrome = 17
	// indent is how far the steps' contents start from the left border.
	indent = 7
	// buttonsInset is how far Start ends from the right edge of the dialog.
	buttonsInset = 7
	// folderWidth is the width of a folder field.
	folderWidth = 44
	// folderStride is the rows each folder takes: its field and the row below.
	folderStride = 2
	// addFolderGap is the space between the last folder and add folder.
	addFolderGap = 2
	// buttonGap is the space between the server buttons, and between the appearances.
	buttonGap = 1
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
	// themeStep heads the theme picker.
	themeStep = "Theme"
	// jellyfinName names the Jellyfin button's server.
	jellyfinName = "Jellyfin"
	// navidromeName names the Navidrome button's server.
	navidromeName = "Navidrome"
	// plexName names the Plex button's server.
	plexName = "Plex"
	// radioName names the Radio button, which adds a station.
	radioName = "Radio"
)

// Draw draws the Welcome dialog in the middle of area. It shows the intro, then the music folders
// with the count of their audio files. The server buttons and the theme picker with its
// appearances follow. Skip and Start sit at the bottom right. A click on a folder focuses it, and
// a click on another control presses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *firstRun) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, title, boxWidth, chrome+folderStride*len(d.folders), pal)
	col := rect.Col + indent
	focus := d.focused()

	cv.Text(rect.Col+box.Inset, rect.Row+introRow, intro, pal.Style(theme.Text, theme.Surface, false),
		rect.Width-box.Insets)

	row := rect.Row + foldersRow
	drawStep(cv, rect.Col+box.Inset, row, 1, caption.FoldersLabel, pal)

	d.drawFolders(cv, col, row+1, pal)

	row += 1 + folderStride*len(d.folders)

	paint := pal.Style(theme.Accent, theme.Surface, false)

	paint.Underline = focus == addFolderControl

	added := cv.Text(col+folderWidth+addFolderGap, row-folderStride, addFolderCopy, paint, -1)
	cv.MarkHover(col+folderWidth+addFolderGap, row-folderStride, added, 1, d.zoneOf(addFolderControl))
	cv.Text(col, row, d.count.countText(), pal.Style(theme.TextMuted, theme.Surface, false), -1)

	row += stepGap
	drawStep(cv, rect.Col+box.Inset, row, stepServers, serversStep, pal)
	form.DrawButtons(cv, col, row+1, buttonGap, []form.Button{
		{
			Tag: d.zoneOf(jellyfinControl), Label: style.GlyphAdd + " " + jellyfinName,
			Kind: form.ButtonSecondary, Focused: focus == jellyfinControl,
		},
		{
			Tag: d.zoneOf(navidromeControl), Label: style.GlyphAdd + " " + navidromeName, Kind: form.ButtonSecondary,
			Focused: focus == navidromeControl,
		},
		{
			Tag: d.zoneOf(plexControl), Label: style.GlyphAdd + " " + plexName, Kind: form.ButtonSecondary,
			Focused: focus == plexControl,
		},
		{
			Tag: d.zoneOf(radioControl), Label: style.GlyphAdd + " " + radioName, Kind: form.ButtonSecondary,
			Focused: focus == radioControl,
		},
	}, pal)

	row += 1 + stepGap
	drawStep(cv, rect.Col+box.Inset, row, stepTheme, themeStep, pal)
	d.drawTheme(cv, col, row+1, focus, pal)

	end := rect.Col + rect.Width - buttonsInset
	start := end - form.ButtonWidth(startCopy)
	skip := start - box.ButtonGap - form.ButtonWidth(skipCopy)

	form.DrawButtons(cv, skip, rect.Row+rect.Height-1-box.ButtonsUp, box.ButtonGap, []form.Button{
		{Tag: d.zoneOf(skipControl), Label: skipCopy, Kind: form.ButtonPlain, Focused: focus == skipControl},
		{Tag: d.zoneOf(startControl), Label: startCopy, Kind: form.ButtonPrimary, Focused: focus == startControl},
	}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out:
//   - one of the two above Skip and Start.
//   - the one below the top border.
//   - the ones after the intro, the count and the server buttons.
//   - the other above Skip and Start.
//   - the one below them.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *firstRun) Gaps() []int {
	// The rows of the count, the server buttons, the theme row and Skip and Start, as draw lays
	// them out below the folders.
	count := foldersRow + 1 + folderStride*len(d.folders)
	servers := count + stepGap + 1
	themes := servers + stepGap + 1
	buttons := chrome + folderStride*len(d.folders) - 1 - box.ButtonsUp

	return []int{buttons - 1, 1, introRow + 1, count + 1, servers + 1, themes + 1, buttons + 1}
}

// zoneOf returns the zone of a control that is not a folder, where a click focuses and presses
// it.
//
// Parameters:
//   - control: the control.
//
// Returns:
//   - dialog.BeneathZone: the zone, at the control's place in the focus order.
func (d *firstRun) zoneOf(control control) dialog.BeneathZone {
	return dialog.BeneathZone{Index: slices.Index(d.controls(), control)}
}

// drawFolders draws the folder fields, one under another, each taking the clicks on its fill.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row of the first folder.
//   - pal: the styles to draw with.
func (d *firstRun) drawFolders(cv *canvas.Canvas, col, row int, pal *style.Palette) {
	for i := range d.folders {
		place := layout.Rect{Col: col, Row: row + i*folderStride, Width: folderWidth, Height: 1}
		form.DrawField(cv, &place, &form.Field{
			Tag: dialog.BeneathZone{Index: i}, Input: &d.folders[i], Label: "", Width: 0, Focused: d.focus.At == i,
			Beside: false,
		}, pal)
	}
}

// drawTheme draws the theme row: the picked theme's name with the menu arrow, then Auto, Dark
// and Light. The picked appearance shows in the accent fill.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row.
//   - focus: the control in focus.
//   - pal: the styles to draw with.
func (d *firstRun) drawTheme(cv *canvas.Canvas, col, row int, focus control, pal *style.Palette) {
	name := d.pick.Name
	if chosen, ok := d.deps.Resolve(d.pick); ok {
		name = chosen.Name
	}

	paint := pal.Style(theme.Accent, theme.Surface, true)

	paint.Underline = focus == themeControl

	picker := cv.Text(col, row, name+style.MenuArrow, paint, -1)
	cv.MarkHover(col, row, picker, 1, d.zoneOf(themeControl))

	col += picker + pickerGap

	segments := make([]form.Button, 0, len(d.appearances))

	for i, each := range d.appearances {
		kind := form.ButtonSecondary
		if each.mode == d.pick.Mode {
			kind = form.ButtonPrimary
		}

		at := autoControl + control(i)

		segments = append(segments, form.Button{
			Tag: d.zoneOf(at), Label: each.label, Kind: kind, Focused: focus == at,
		})
	}

	form.DrawButtons(cv, col, row, buttonGap, segments, pal)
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
