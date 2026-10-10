// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// libraryScannedMsg delivers the outcome of a scan of the music folders: the one the first run
// starts after keeping them, the one gofi library scan asks for, or a rescan the running gofi
// starts itself.
type libraryScannedMsg struct {
	// err is the failure, or nil.
	err error
	// changed reports whether the scan added, changed or removed a track, which the local
	// files' listings and count then show.
	changed bool
}

// welcomeDismissedMsg delivers the outcome of recording the first run dismissed.
type welcomeDismissedMsg struct {
	// err is the failure, or nil.
	err error
}

// dismiss records in ui.first_run that the first run was dismissed, so it shows at no later
// start until the setting is reset.
//
// Returns:
//   - tea.Cmd: the write, which delivers a welcomeDismissedMsg, or nil without a store.
func (w *welcomeState) dismiss() tea.Cmd {
	if w.store == nil {
		return nil
	}

	store := w.store

	return w.run(func(ctx context.Context) tea.Msg {
		_, err := store.Set(ctx, firstRunSetting, []string{"false"})
		if err != nil {
			err = fmt.Errorf("set %s: %w", firstRunSetting, err)
		}

		return welcomeDismissedMsg{err: err}
	})
}

// skip closes the dialog keeping nothing it picked: the screen goes back to the theme it
// showed, and the count in flight stops. The first run shows no more.
//
// Returns:
//   - tea.Cmd: the command that records the first run dismissed, or nil without a store.
func (w *welcomeState) skip() tea.Cmd {
	w.stopCount()
	w.apply(w.kept.name, w.kept.mode)

	return w.dismiss()
}

// start keeps what the dialog picked: the folders, which are then scanned, and the theme. The
// count in flight stops, and the first run shows no more.
//
// Returns:
//   - tea.Cmd: the commands that keep the folders and scan them, delivering a
//     libraryScannedMsg, keep the theme, delivering a settingsSavedMsg, and record the first run
//     dismissed.
func (w *welcomeState) start() tea.Cmd {
	w.stopCount()

	folders, setup, store, pick := w.folderTexts(), w.setup, w.store, w.pick

	cmds := []tea.Cmd{w.dismiss()}

	if len(folders) > 0 {
		cmds = append(cmds, w.run(func(ctx context.Context) tea.Msg {
			err := setup.KeepFolders(ctx, folders)
			if err != nil {
				return libraryScannedMsg{err: err, changed: false}
			}

			_, err = setup.Scan(ctx)

			return libraryScannedMsg{err: err, changed: err == nil}
		}))
	}

	if store != nil {
		cmds = append(cmds, w.run(func(ctx context.Context) tea.Msg {
			return settingsSavedMsg{err: savePick(ctx, store, pick)}
		}))
	}

	return tea.Batch(cmds...)
}
