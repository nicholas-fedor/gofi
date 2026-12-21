// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// dismissedMsg delivers the outcome of recording the first run dismissed.
type dismissedMsg struct {
	// err is the failure, or nil.
	err error
}

// tickMsg ends the pause after a folder changed, when the count starts unless the folders changed
// again.
type tickMsg struct {
	// gen is the count's number.
	gen uint64
}

// countedMsg delivers the outcome of a count.
type countedMsg struct {
	// err is the failure, such as the count being stopped, or nil.
	err error
	// files is how many audio files the folders hold.
	files int
	// gen is the count's number.
	gen uint64
	// missing reports whether no folder could be opened.
	missing bool
}

// Land takes in the outcome of a count, or the pause before one, neither of which closes the
// dialog.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - cmd: the count the pause starts, or nil.
//   - closed: always false.
//   - ok: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *firstRun) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	switch msg := msg.(type) {
	case tickMsg:
		if msg.gen != d.gen {
			return nil, false, true
		}

		return d.startCount(), false, true
	case countedMsg:
		d.landCount(&msg)

		return nil, false, true
	default:
		return nil, false, false
	}
}

// dismiss records in ui.first_run that the first run was dismissed, so it shows at no later start
// until the setting is reset.
//
// Returns:
//   - tea.Cmd: the write, which delivers a dismissedMsg, or nil when the dialog dismisses for the
//     session only.
func (d *firstRun) dismiss() tea.Cmd {
	store := d.deps.Settings
	if store == nil {
		return nil
	}

	return d.rt.Run(func(ctx context.Context) tea.Msg {
		err := settings.Put(ctx, store, settings.FirstRun, false)
		if err != nil {
			err = fmt.Errorf("set %s: %w", settings.FirstRunKey, err)
		}

		return dismissedMsg{err: err}
	})
}

// keep keeps folders as the music folders and scans them.
//
// Parameters:
//   - folders: the folders.
//
// Returns:
//   - tea.Cmd: the work, which delivers an [ask.ScannedMsg].
func (d *firstRun) keep(folders []string) tea.Cmd {
	setup := d.deps.Setup

	return d.rt.Run(func(ctx context.Context) tea.Msg {
		err := setup.KeepFolders(ctx, folders)
		if err != nil {
			return ask.ScannedMsg{Err: err, Changed: false}
		}

		_, err = setup.Scan(ctx)

		return ask.ScannedMsg{Err: err, Changed: err == nil}
	})
}

// skip closes the dialog and keeps nothing it picked. The screen goes back to the theme stored in
// the settings, and the count in flight stops, and the first run shows no more.
//
// Returns:
//   - tea.Cmd: the command that records the first run dismissed, or nil.
func (d *firstRun) skip() tea.Cmd {
	d.stopCount()

	kept := d.deps.Kept()
	d.deps.Apply(kept.Name, kept.Mode)

	return d.dismiss()
}

// start keeps what the dialog picked, the folders and the theme, and then has the folders scanned.
// The count in flight stops, and the first run shows no more.
//
// Returns:
//   - tea.Cmd: the commands that record the first run dismissed and keep the theme, and the one
//     that keeps the folders and scans them.
func (d *firstRun) start() tea.Cmd {
	d.stopCount()

	folders := d.folderTexts()
	cmds := []tea.Cmd{d.dismiss()}

	if len(folders) > 0 {
		cmds = append(cmds, d.keep(folders))
	}

	if d.deps.KeepTheme != nil {
		cmds = append(cmds, d.deps.KeepTheme(d.pick))
	}

	return tea.Batch(cmds...)
}
