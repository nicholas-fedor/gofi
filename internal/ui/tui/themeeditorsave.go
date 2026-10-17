// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/confirm"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// themeSavedMsg delivers the outcome of saving the theme the editor made or changed.
type themeSavedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the editor that asked.
	owner *themeEditor
	// saved is the theme saved.
	saved *theme.Theme
	// path is the file the theme went to, or "" when it was not saved.
	path string
	// gen is the save's number.
	gen uint64
}

// Theme editor toast copy, from the theme toasts legend.
const (
	// toastSavedTitle comes before the name of a theme the editor saved, as in Saved theme gofi
	// Dark copy. The file's path is the body.
	toastSavedTitle = "Saved theme "
	// toastSaveFailedTitle reports a theme the editor did not save.
	toastSaveFailedTitle = "Could not save theme"
)

// The save of a theme names the editor that asked.
var _ dialog.Outcome = themeSavedMsg{}

// Call returns the editor that asked for the save, and the save's number.
//
// Returns:
//   - any: the editor.
//   - uint64: the save's number.
func (m themeSavedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// cancel closes the editor, or asks first with Discard changes when anything changed.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the editor closed.
func (d *themeEditor) cancel() (tea.Cmd, bool) {
	if !d.changed() {
		return nil, true
	}

	name := d.name.Text()
	if name == "" {
		name = d.startName
	}

	line := name + style.Separator + format.Count(d.changes(), colourCopy, coloursCopy) + changedCopy

	d.confirm = confirmdialog.New(discardTitle, discardCopy, []confirmdialog.Line{{Text: line, Tone: theme.TextMuted}},
		func() tea.Cmd {
			d.discarded = true

			return nil
		})

	return nil, false
}

// closeConfirm takes in Discard changes closing: Discard closes the editor too, and Cancel goes
// back to it.
//
// Returns:
//   - bool: whether the editor closed.
func (d *themeEditor) closeConfirm() bool {
	d.confirm = nil

	return d.discarded
}

// contrastStatus returns the status line of the contrast check, and the pairs below the
// contrast policy for the line below it, joined by a dot: readable, or hard to read with how
// many pairs fall short. A refused or failed save shows its own status line, with no pairs,
// until the next edit.
//
// Returns:
//   - form.Status: the status line.
//   - string: the pairs, such as accent on bg 1.8 < 4.5:1, or "".
func (d *themeEditor) contrastStatus() (form.Status, string) {
	if d.status.Tone != form.ToneNone {
		return d.status, ""
	}

	unmet := theme.Unmet(d.draft)
	if len(unmet) == 0 {
		return form.Status{Text: status.ReadableCopy, Tone: form.ToneDone}, ""
	}

	pairs := make([]string, 0, len(unmet))
	for _, rule := range unmet {
		pairs = append(pairs, theme.Shortfall(d.draft, rule))
	}

	return status.HardToRead(len(unmet)), strings.Join(pairs, style.Separator)
}

// failing reports whether a token is drawn on another in a pair below the contrast policy.
//
// Parameters:
//   - tok: the token.
//
// Returns:
//   - bool: whether the token is in a pair that falls short.
func (d *themeEditor) failing(tok theme.Token) bool {
	for _, rule := range theme.Unmet(d.draft) {
		if rule.FG == tok {
			return true
		}
	}

	return false
}

// save saves the theme, below the contrast policy too, unless a save runs already: a new theme
// in a new file named by the ID its name gives, and a theme the user saved before over its own
// file. A name left empty, or a name or an ID another theme has, is refused in the status line.
//
// Returns:
//   - tea.Cmd: the save, which delivers a themeSavedMsg, or nil.
func (d *themeEditor) save() tea.Cmd {
	if d.busy {
		return nil
	}

	name := d.name.Text()
	if name == "" {
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return nil
	}

	d.redraft()

	if theme.Taken(d.taken, d.draft.ID, name) {
		d.status = form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}

		return nil
	}

	d.busy, d.gen = true, d.gen+1

	keeper, gen, saved, replaced := d.keeper, d.gen, d.draft, d.id != ""

	return d.run(func(ctx context.Context) tea.Msg {
		write := keeper.CreateTheme
		if replaced {
			write = keeper.ReplaceTheme
		}

		path, err := write(ctx, saved)

		return themeSavedMsg{err: err, owner: d, saved: saved, path: path, gen: gen}
	})
}

// savedStatus returns the status line of a failed save: a file that another theme took
// meanwhile says the name is taken, and any other failure, which a toast reports, leaves the
// line to the contrast check.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - form.Status: the status line.
func savedStatus(err error) form.Status {
	if errors.Is(err, theme.ErrThemeTaken) {
		return form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}
	}

	return form.Status{Text: "", Tone: form.ToneNone}
}

// landThemeSaved takes in the theme the editor saved: the theme joins the themes the model
// paints with, or takes the place of the one it changed, the Settings view lists it with the
// cursor on it and keeps it as the theme in use, and an info toast names the file. A failure
// is logged and reported in an error toast that points at the log, while the editor keeps the
// edits. A name taken meanwhile is the editor's to say.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command that keeps the pick and the toast's timer, or nil.
func (m *Model) landThemeSaved(msg *themeSavedMsg) tea.Cmd {
	switch {
	case errors.Is(msg.err, theme.ErrThemeTaken):
		return nil
	case msg.err != nil:
		m.log.Warn().Err(msg.err).Msg("could not save the theme")

		return m.view.toasts.Push(toast.Error, toastSaveFailedTitle, toast.LogBody)
	default:
		// The theme was saved.
	}

	pushed := m.view.toasts.Push(toast.Info, toastSavedTitle+msg.saved.Name,
		canvas.FitTail(shortenHome(msg.path), toast.BodyWidth))

	m.opts.Themes = withTheme(m.opts.Themes, msg.saved)

	if m.view.settings == nil {
		m.applyTheme(msg.saved.ID, m.opts.Appearance)

		return pushed
	}

	cmd := m.view.settings.put(msg.saved)
	m.view.settings.resize(panelHeight(m.height))

	return tea.Batch(cmd, pushed)
}
