// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strings"
)

// desktopEntrySuffix ends a desktop entry's ID, which names a terminal installed on the system
// rather than a command.
const desktopEntrySuffix = ".desktop"

// DropCommands leaves out of settings read from a file the ones that would run a command. A file
// from elsewhere must not set them. That is desktop.terminal holding a command rather than a
// terminal's desktop entry, since the tray icon and the widget run it as it is. The user sets such
// a command themselves, in Settings or with gofi config set.
//
// Parameters:
//   - values: the arguments of each setting, by its dotted key, which DropCommands changes.
//
// Returns:
//   - []string: the keys left out.
func DropCommands(values map[string][]string) []string {
	args, ok := values[TerminalKey]
	if !ok {
		return nil
	}

	value := strings.TrimSpace(strings.Join(args, " "))
	if value == "" || strings.HasSuffix(value, desktopEntrySuffix) && !strings.ContainsAny(value, " \t") {
		return nil
	}

	delete(values, TerminalKey)

	return []string{TerminalKey}
}
