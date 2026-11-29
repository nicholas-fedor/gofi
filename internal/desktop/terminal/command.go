// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import "strings"

// Command returns the command line that runs argv in a terminal.
//
// It holds, in order:
//   - the terminal's own command line, its program as an absolute path.
//   - the arguments that set the window's app ID and title, where the terminal takes them.
//   - its execution argument and argv.
//
// Parameters:
//   - entry: the terminal, as Default or Find returned it.
//   - appID: the window's app ID, which a desktop matches to the app's icon.
//   - title: the window's title.
//   - argv: the command to run in it.
//
// Returns:
//   - []string: the command line.
//   - error: a not-found failure when the terminal's program is not found.
func (f *Finder) Command(entry *Entry, appID, title string, argv []string) ([]string, error) {
	program, err := f.Which(entry.Exec[0])
	if err != nil {
		return nil, err
	}

	cmd := append([]string{program}, entry.Exec[1:]...)

	cmd = appendOption(cmd, entry.appIDArg, appID)
	cmd = appendOption(cmd, entry.titleArg, title)

	if arg := entry.commandArg(); arg != "" {
		cmd = append(cmd, arg)
	}

	return append(cmd, argv...), nil
}

// commandArg returns the argument the terminal takes before a command.
//
// Returns:
//   - string: the argument, or "" when the terminal takes the command as it is.
func (e *Entry) commandArg() string {
	if e.execArg == nil {
		return defaultExecArg
	}

	return *e.execArg
}

// appendOption appends an option with its value. They go in one argument when the option ends
// with = and in two otherwise. Nothing is appended when the terminal has no such option.
//
// Parameters:
//   - cmd: the command line so far.
//   - option: the option, such as --class or --title=, or "".
//   - value: the value.
//
// Returns:
//   - []string: the command line.
func appendOption(cmd []string, option, value string) []string {
	switch {
	case option == "":
		return cmd
	case strings.HasSuffix(option, "="):
		return append(cmd, option+value)
	default:
		return append(cmd, option, value)
	}
}
