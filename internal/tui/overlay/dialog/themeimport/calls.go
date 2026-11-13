// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// edited takes in a change of the path: the file read before is dropped, and the new one is read
// after a pause.
//
// Returns:
//   - tea.Cmd: the pause, which delivers a tickMsg.
func (d *Dialog) edited() tea.Cmd {
	d.gen++

	d.imported, d.status = nil, form.Status{Text: "", Tone: form.ToneNone}

	owner, gen := d, d.gen

	return tea.Tick(readDebounce, func(time.Time) tea.Msg { return tickMsg{owner: owner, gen: gen} })
}

// keep keeps a theme of the file read, unless one is being kept.
//
// Parameters:
//   - th: the theme to keep: the file's colors, or the adjusted ones.
//
// Returns:
//   - tea.Cmd: the call, which delivers an [ask.ThemeKeptMsg], or nil.
func (d *Dialog) keep(th *theme.Theme) tea.Cmd {
	if d.busy {
		return nil
	}

	d.busy, d.gen = true, d.gen+1

	keeper, gen := d.deps.Keeper, d.gen

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		return ask.ThemeKeptMsg{Err: keeper.KeepTheme(ctx, th), Owner: d, Kept: th, Gen: gen}
	})
}

// read reads the file the path names, unless the path is empty.
//
// Returns:
//   - tea.Cmd: the read, which delivers a readMsg, or nil.
func (d *Dialog) read() tea.Cmd {
	if d.file.Empty() {
		return nil
	}

	d.gen++

	keeper, gen, path, taken := d.deps.Keeper, d.gen, d.file.Text(), d.taken

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		imported, err := keeper.ReadTheme(ctx, path, taken)

		return readMsg{err: err, owner: d, imported: imported, gen: gen}
	})
}
