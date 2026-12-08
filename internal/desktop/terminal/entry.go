// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Entry is a terminal's desktop entry, as far as opening a command in it needs.
type Entry struct {
	// execArg is the argument before a command, or nil when the entry names none.
	execArg *string
	// ID is the entry's desktop file ID, such as "org.kde.konsole.desktop".
	ID string
	// Name is the terminal's name, such as Konsole.
	Name string
	// TryExec names the program that must be installed for the entry to apply, or is "".
	TryExec string
	// appIDArg is the argument that sets the window's app ID, or "".
	appIDArg string
	// titleArg is the argument that sets the window's title, or "".
	titleArg string
	// Exec is the command line that starts the terminal, without field codes.
	Exec []string
	// Categories are the entry's categories, such as KDE and TerminalEmulator.
	Categories []string
	// OnlyShowIn names the desktops the entry is for alone, or is empty.
	OnlyShowIn []string
	// NotShowIn names the desktops the entry is not for.
	NotShowIn []string
	// Hidden reports whether the entry is deleted, as Hidden=true says.
	Hidden bool
	// application reports whether the entry is of Type=Application.
	application bool
}

// Keys of a desktop entry, the terminal spec's with and without the X- of its proposed status.
const (
	// entryGroup is the group the keys are in.
	entryGroup = "[Desktop Entry]"
	// terminalCategory marks a terminal's entry.
	terminalCategory = "TerminalEmulator"
)

// errNoExec is returned for an entry without a command line.
var errNoExec = errors.New("desktop entry has no Exec")

// parseEntry reads a desktop entry's [Desktop Entry] group.
//
// Parameters:
//   - id: the entry's desktop file ID.
//   - r: the entry's file.
//
// Returns:
//   - Entry: the entry.
//   - error: a read failure, a command line that does not parse, or a refusal of an entry without one.
func parseEntry(id string, r io.Reader) (Entry, error) {
	keys, err := readGroup(r)
	if err != nil {
		return Entry{}, fmt.Errorf("read %s: %w", id, err)
	}

	execLine, ok := keys["Exec"]
	if !ok {
		return Entry{}, fmt.Errorf("%s: %w", id, errNoExec)
	}

	argv, err := splitExec(unescape(execLine))
	if err != nil {
		return Entry{}, fmt.Errorf("%s: %w", id, err)
	}

	if len(argv) == 0 {
		return Entry{}, fmt.Errorf("%s: %w", id, errNoExec)
	}

	entry := Entry{
		execArg: lookup(keys, "TerminalArgExec", "ExecArg"), ID: id, Name: unescape(keys["Name"]),
		TryExec: unescape(keys["TryExec"]), appIDArg: deref(lookup(keys, "TerminalArgAppId")),
		titleArg: deref(lookup(keys, "TerminalArgTitle")), Exec: argv, Categories: list(keys["Categories"]),
		OnlyShowIn: list(keys["OnlyShowIn"]), NotShowIn: list(keys["NotShowIn"]), Hidden: keys["Hidden"] == "true",
		application: keys["Type"] == "Application",
	}

	if entry.Name == "" {
		entry.Name = strings.TrimSuffix(id, ".desktop")
	}

	return entry, nil
}

// isTerminal reports whether the entry is an application of the TerminalEmulator category that
// is not deleted.
//
// Returns:
//   - bool: whether it is a terminal.
func (e *Entry) isTerminal() bool {
	return e.application && !e.Hidden && slices.Contains(e.Categories, terminalCategory)
}

// showsIn reports whether the entry is for one of the desktops, as OnlyShowIn and NotShowIn say.
//
// Parameters:
//   - desktops: the current desktops, as XDG_CURRENT_DESKTOP lists them.
//
// Returns:
//   - bool: whether it is for them.
func (e *Entry) showsIn(desktops []string) bool {
	for _, desktop := range desktops {
		if containsFold(e.NotShowIn, desktop) {
			return false
		}
	}

	if len(e.OnlyShowIn) == 0 {
		return true
	}

	for _, desktop := range desktops {
		if containsFold(e.OnlyShowIn, desktop) {
			return true
		}
	}

	return false
}

// readGroup reads the keys of the [Desktop Entry] group, leaving out the localized ones and
// comments.
//
// Parameters:
//   - r: the file.
//
// Returns:
//   - map[string]string: the raw values by key.
//   - error: the read failure.
func readGroup(r io.Reader) (map[string]string, error) {
	keys := map[string]string{}
	inGroup := false
	lines := bufio.NewScanner(r)

	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())

		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "["):
			inGroup = line == entryGroup
		case inGroup:
			keep(keys, line)
		default:
		}
	}

	err := lines.Err()
	if err != nil {
		return nil, fmt.Errorf("read desktop entry: %w", err)
	}

	return keys, nil
}

// keep keeps a key line's value, unless the key is localized or seen already.
//
// Parameters:
//   - keys: the values by key.
//   - line: the line, such as "Exec=konsole".
func keep(keys map[string]string, line string) {
	key, value, ok := strings.Cut(line, "=")

	key = strings.TrimSpace(key)

	if _, seen := keys[key]; ok && !seen && !strings.Contains(key, "[") {
		keys[key] = strings.TrimSpace(value)
	}
}

// lookup returns the first key present, each tried as the spec's X- key, then plain.
//
// Parameters:
//   - keys: the entry's keys.
//   - names: the keys, without X-.
//
// Returns:
//   - *string: the unescaped value, or nil when no key is present.
func lookup(keys map[string]string, names ...string) *string {
	for _, name := range names {
		for _, key := range []string{"X-" + name, name} {
			if value, ok := keys[key]; ok {
				unescaped := unescape(value)

				return &unescaped
			}
		}
	}

	return nil
}

// deref returns a value, or "" for nil.
//
// Parameters:
//   - value: the value.
//
// Returns:
//   - string: the value.
func deref(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

// list splits a list value at its semicolons.
//
// Parameters:
//   - value: the raw value, such as Qt;KDE;TerminalEmulator;.
//
// Returns:
//   - []string: the items.
func list(value string) []string {
	items := []string{}

	for item := range strings.SplitSeq(value, ";") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}

	return items
}

// unescape expands a string value's escapes: \s, \n, \t, \r and \\.
//
// Parameters:
//   - value: the raw value.
//
// Returns:
//   - string: the value.
func unescape(value string) string {
	var out strings.Builder

	for i := 0; i < len(value); i++ {
		if value[i] != '\\' || i+1 == len(value) {
			out.WriteByte(value[i])

			continue
		}

		i++

		switch value[i] {
		case 's':
			out.WriteByte(' ')
		case 'n':
			out.WriteByte('\n')
		case 't':
			out.WriteByte('\t')
		case 'r':
			out.WriteByte('\r')
		default:
			out.WriteByte('\\')
			out.WriteByte(value[i])
		}
	}

	return strings.ReplaceAll(out.String(), `\\`, `\`)
}

// containsFold reports whether items holds name, matched case-insensitively.
//
// Parameters:
//   - items: the items.
//   - name: the name.
//
// Returns:
//   - bool: whether it does.
func containsFold(items []string, name string) bool {
	return slices.ContainsFunc(items, func(item string) bool { return strings.EqualFold(item, name) })
}
