// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// scrobbleUnlinkedMsg delivers the outcome of unlinking a scrobbling service.
type scrobbleUnlinkedMsg struct {
	// err is the failure, or nil.
	err error
}

// Layout of the scrobbling link dialogs, from their boards.
const (
	// linkWidth is the width of a link dialog, borders included.
	linkWidth = 64
	// linkIntroRows is how far a link dialog's form sits below where a form starts: the line
	// that names the page to visit, and a blank row.
	linkIntroRows = 2
)

// Copy of the dialog that asks before a scrobbling service is unlinked.
const (
	// unlinkTitleCopy starts the dialog's title, before the service's name.
	unlinkTitleCopy = "Unlink "
	// dropsCopy starts the line that counts the queued plays the unlink drops.
	dropsCopy = "Drops "
	// queuedPlayCopy follows a count of one queued play.
	queuedPlayCopy = " queued play"
	// queuedPlaysCopy follows a count of queued plays.
	queuedPlaysCopy = " queued plays"
	// nothingQueuedCopy says no play waits for the service.
	nothingQueuedCopy = "No plays are queued for it"
)

// drawLinkIntro draws the line of a link dialog that names the page to visit, with the page in
// the accent, bold and underlined, as the Link Plex dialog draws its page.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box, including its border.
//   - lead: the text before the page.
//   - page: the page.
//   - tail: the text after the page, or "".
//   - pal: the styles to draw with.
func drawLinkIntro(cv *canvas.Canvas, box *layout.Rect, lead, page, tail string, pal *style.Palette) {
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets
	text := pal.Style(theme.Text, theme.Surface, false)

	link := pal.Style(theme.Accent, theme.Surface, true)

	link.Underline = true

	at := col + cv.Text(col, box.Row+form.Top, lead, text, width)

	at += cv.Text(at, box.Row+form.Top, page, link, max(col+width-at, 0))
	cv.Text(at, box.Row+form.Top, tail, text, max(col+width-at, 0))
}

// drawLinkForm draws a link dialog's form below its intro line: its fields, the status line,
// and the buttons at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box, including its border.
//   - fields: the fields, top down.
//   - status: the status line.
//   - buttons: the buttons at the right.
//   - pal: the styles to draw with.
func drawLinkForm(cv *canvas.Canvas, box *layout.Rect, fields []form.Field, status *form.Status, buttons []form.Button,
	pal *style.Palette,
) {
	below := *box

	below.Row += linkIntroRows

	form.Draw(cv, &below, fields, status, nil, buttons, pal)
}

// linkFormGaps returns the blank rows of a link dialog in the order a short area leaves them
// out: the form's own, the one below the top border among them and the others below the intro
// line, and then the row below the intro line.
//
// Parameters:
//   - fields: the number of fields.
//
// Returns:
//   - []int: the rows, counted from the top border.
func linkFormGaps(fields int) []int {
	gaps := form.Gaps(fields)
	for i := range gaps {
		if gaps[i] > 1 {
			gaps[i] += linkIntroRows
		}
	}

	return append(gaps, form.Top+1)
}

// linkFormHeight returns the height of a link dialog's form with fields fields.
//
// Parameters:
//   - fields: the number of fields.
//
// Returns:
//   - int: the height, borders included.
func linkFormHeight(fields int) int {
	return form.Height(fields) + linkIntroRows
}

// scrobbleChanged returns the command that tells the Settings view a service was linked or
// unlinked.
//
// Returns:
//   - tea.Cmd: the command, which delivers a scrobbleChangedMsg.
func scrobbleChanged() tea.Cmd {
	return func() tea.Msg { return scrobbleChangedMsg{} }
}

// openScrobbleLink opens the link dialog of a scrobbling service, unless the model has nothing
// to link with.
//
// Parameters:
//   - service: [scrobble.ListenBrainz] or [scrobble.Lastfm].
func (m *Model) openScrobbleLink(service string) {
	linker := m.opts.Hooks.Scrobble
	if linker == nil {
		return
	}

	switch service {
	case scrobble.ListenBrainz:
		m.openDialog(newListenBrainzDialog(linker, m.run))
	case scrobble.Lastfm:
		m.openDialog(newLastfmDialog(m.ctx, linker, m.run))
	default:
		// No other service links.
	}
}

// openScrobbleUnlink opens the dialog that asks before a scrobbling service is unlinked, which
// warns of the queued plays the unlink drops, unless the model has nothing to unlink with.
//
// Parameters:
//   - service: [scrobble.ListenBrainz] or [scrobble.Lastfm].
func (m *Model) openScrobbleUnlink(service string) {
	linker, state := m.opts.Hooks.Scrobble, m.view.settings
	if linker == nil || state == nil {
		return
	}

	_, user, queued := state.linkOf(service)

	drops := nothingQueuedCopy

	switch {
	case queued == 1:
		drops = dropsCopy + "1" + queuedPlayCopy
	case queued > 1:
		drops = dropsCopy + format.Thousands(queued) + queuedPlaysCopy
	default:
		// No play waits.
	}

	lines := []confirmLine{{text: drops, tone: theme.TextDim}}
	if user != "" {
		lines = append([]confirmLine{{text: linkedAsCopy + user, tone: theme.TextMuted}}, lines...)
	}

	run := m.run

	m.openDialog(newSettingsConfirm(unlinkTitleCopy+scrobbleName(service), unlinkCopy, lines, func() tea.Cmd {
		return run(func(ctx context.Context) tea.Msg {
			return scrobbleUnlinkedMsg{err: linker.UnlinkScrobble(ctx, service)}
		})
	}))
}
