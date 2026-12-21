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
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/importer"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// tickMsg delivers the end of the pause after the file's path changed.
type tickMsg struct {
	// owner is the dialog that waits.
	owner any
	// gen is the change's number.
	gen uint64
}

// readMsg delivers a theme file read for import.
type readMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner any
	// imported is the file read, or nil.
	imported *importer.Imported
	// gen is the call's number.
	gen uint64
}

// The dialog's calls identify the dialog that asked.
var (
	_ dialog.Outcome = tickMsg{}
	_ dialog.Outcome = readMsg{}
	_ dialog.Outcome = ask.ThemeKeptMsg{}
)

// Call returns the dialog that asked for a read of a theme file, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m readMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for the pause after the theme file changed, and the call's
// number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m tickMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// edited takes in a change of the path, dropping the file read before and reading the new one after
// a pause.
//
// Returns:
//   - tea.Cmd: the pause, which delivers a tickMsg.
func (d *importTheme) edited() tea.Cmd {
	d.gen++

	d.imported, d.status = nil, form.Status{Text: "", Tone: form.ToneNone}

	owner, gen := d, d.gen

	return tea.Tick(readDebounce, func(time.Time) tea.Msg { return tickMsg{owner: owner, gen: gen} })
}

// keep keeps a theme of the file read, unless one is being kept.
//
// Parameters:
//   - th: the theme to keep, with the file's colors or the adjusted ones.
//
// Returns:
//   - tea.Cmd: the call, which delivers an [ask.ThemeKeptMsg], or nil.
func (d *importTheme) keep(th *theme.Theme) tea.Cmd {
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
func (d *importTheme) read() tea.Cmd {
	if d.file.Empty() {
		return nil
	}

	d.gen++

	read, gen, path, taken := d.deps.Read, d.gen, d.file.Text(), d.taken

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		imported, err := read(ctx, path, taken)

		return readMsg{err: err, owner: d, imported: imported, gen: gen}
	})
}
