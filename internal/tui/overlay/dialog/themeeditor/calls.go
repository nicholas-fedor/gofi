// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// The save of a theme identifies the editor that asked.
var _ dialog.Outcome = ask.ThemeSavedMsg{}

// save saves the theme, even one below the contrast policy, unless a save runs already.
//
// A new theme goes in a new file named by the ID its name gives. A theme the user saved before goes
// over its own file. The status line refuses a name left empty and a name or an ID another theme
// has.
//
// Returns:
//   - tea.Cmd: the save, which delivers an [ask.ThemeSavedMsg], or nil.
func (d *editor) save() tea.Cmd {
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

	files, gen, saved, replaced := d.deps.Keeper, d.gen, d.draft, d.id != ""

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		write := files.CreateTheme
		if replaced {
			write = files.ReplaceTheme
		}

		path, err := write(ctx, saved)

		return ask.ThemeSavedMsg{Err: err, Owner: d, Saved: saved, Path: path, Gen: gen}
	})
}

// savedStatus returns the status line of a failed save. A file that another theme took
// meanwhile says the name is taken. Any other failure leaves the line to the contrast check,
// and a toast reports it.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - form.Status: the status line.
func savedStatus(err error) form.Status {
	if errors.Is(err, keeper.ErrThemeTaken) {
		return form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}
	}

	return form.Status{Text: "", Tone: form.ToneNone}
}
