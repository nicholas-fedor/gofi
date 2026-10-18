// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// homePrefix starts a path in the user's home directory, as a shell writes it.
const homePrefix = "~/"

// signInToasts pushes a warning for each server that needs signing in to and did not before,
// such as one whose token was refused, or for each that needs it from the start.
//
// Parameters:
//   - before: the sources as they were listed before, or nil to warn of every server that
//     needs signing in to.
//
// Returns:
//   - tea.Cmd: the timers of the warnings, or nil when none was pushed.
func (m *Model) signInToasts(before []menuEntry) tea.Cmd {
	was := make(map[string]accounts.Status, len(before))
	for _, entry := range before {
		was[entry.key] = entry.status
	}

	all := m.lineup.all()
	cmds := make([]tea.Cmd, 0, len(all))

	for i := range all {
		if all[i].Status != accounts.StatusSignIn || was[all[i].Key] == accounts.StatusSignIn {
			continue
		}

		title := toast.SignInTitle(all[i].Kind, all[i].Name)

		cmds = append(cmds, m.view.toasts.Push(toast.Warning, title, toast.SignInBody))
	}

	return tea.Batch(cmds...)
}

// shortenHome puts ~/ in place of the user's home directory at the start of a path, as the
// Import theme dialog writes a path.
//
// Parameters:
//   - path: the path.
//
// Returns:
//   - string: the path, with ~/ in place of the home directory, or the path as it is when it
//     lies outside the home directory or the home directory is not known.
func shortenHome(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}

	rest, ok := strings.CutPrefix(path, home+string(filepath.Separator))
	if !ok {
		return path
	}

	return homePrefix + filepath.ToSlash(rest)
}
