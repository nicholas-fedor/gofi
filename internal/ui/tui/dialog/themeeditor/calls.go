// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// save saves the theme, below the contrast policy too, unless a save runs already: a new theme
// in a new file named by the ID its name gives, and a theme the user saved before over its own
// file. A name left empty, or a name or an ID another theme has, is refused in the status line.
//
// Returns:
//   - tea.Cmd: the save, which delivers a [SavedMsg], or nil.
func (d *Dialog) save() tea.Cmd {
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

	keeper, gen, saved, replaced := d.deps.Keeper, d.gen, d.draft, d.id != ""

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		write := keeper.CreateTheme
		if replaced {
			write = keeper.ReplaceTheme
		}

		path, err := write(ctx, saved)

		return SavedMsg{Err: err, Owner: d, Saved: saved, Path: path, Gen: gen}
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
