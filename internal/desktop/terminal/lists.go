// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// preferences reads the xdg-terminals.list files in this order:
//   - of each config folder, the current desktops' lists, then the general one.
//   - the same of each system data folder's xdg-terminal-exec folder.
//   - last, the defaults of the reference implementation.
//
// For each entry, what is read first applies.
//
// Returns:
//   - preferences: what the lists say.
func (f *Finder) preferences() preferences {
	prefs := preferences{execArgs: map[string]string{}, excluded: map[string]bool{}, explicit: nil}
	seen := map[string]bool{}

	for _, path := range f.listPaths() {
		readList(path, &prefs, seen)
	}

	for id, arg := range knownExecArgs {
		if _, ok := prefs.execArgs[id]; !ok {
			prefs.execArgs[id] = arg
		}
	}

	for _, id := range knownExcluded {
		if !seen[id] {
			prefs.excluded[id] = true
		}
	}

	return prefs
}

// listPaths returns the paths of the lists, in order of decreasing priority.
//
// Returns:
//   - []string: the paths.
func (f *Finder) listPaths() []string {
	var names []string

	for _, desktop := range f.dirs.Desktops {
		if desktop != "" {
			names = append(names, strings.ToLower(desktop)+"-"+listName)
		}
	}

	names = append(names, listName)

	paths := make([]string, 0, len(names)*(len(f.dirs.Config)+len(f.dirs.SystemData)))

	for _, dir := range f.dirs.Config {
		for _, name := range names {
			paths = append(paths, filepath.Join(dir, name))
		}
	}

	for _, dir := range f.dirs.SystemData {
		for _, name := range names {
			paths = append(paths, filepath.Join(dir, listDir, name))
		}
	}

	return paths
}

// readList reads one list into the preferences. A list has:
//   - entry IDs to prefer.
//   - entry IDs led by - to exclude from the fallback, or by + to keep in it.
//   - the execution argument directives.
//
// An ID already seen is skipped, as is a line the list cannot mean.
//
// Parameters:
//   - path: the list.
//   - prefs: what the lists said so far.
//   - seen: the entry IDs the lists named so far.
func readList(path string, prefs *preferences, seen map[string]bool) {
	file, err := os.Open(path)
	if err != nil {
		return
	}

	defer func() { _ = file.Close() }()

	lines := bufio.NewScanner(file)

	for lines.Scan() {
		prefs.take(strings.TrimSpace(lines.Text()), seen)
	}
}

// take takes one line of a list.
//
// Parameters:
//   - line: the line, trimmed.
//   - seen: the entry IDs the lists named so far.
func (p *preferences) take(line string, seen map[string]bool) {
	switch {
	case line == "" || strings.HasPrefix(line, "#"):
	case strings.HasPrefix(line, execArgDirective):
		id, arg, ok := strings.Cut(strings.TrimPrefix(line, execArgDirective), ":")
		if _, set := p.execArgs[id]; ok && !set {
			p.execArgs[id] = arg
		}
	case strings.HasPrefix(line, "-"), strings.HasPrefix(line, "+"):
		p.mark(line, seen)
	case strings.Contains(line, ".desktop"):
		p.prefer(line, seen)
	default:
		// Directives this finder does not know are left alone, as the specification asks.
	}
}

// execArgOf returns an entry's execution argument: its own, else the lists', else -e.
//
// Parameters:
//   - entry: the entry.
//   - prefs: the preferences.
//
// Returns:
//   - *string: the argument, "" for none.
func execArgOf(entry *Entry, prefs *preferences) *string {
	if entry.execArg != nil {
		return entry.execArg
	}

	arg, ok := prefs.execArgs[entry.ID]
	if !ok {
		arg = defaultExecArg
	}

	return &arg
}

// mark takes a line that excludes an entry from the fallback, -, or keeps it there, +.
//
// Parameters:
//   - line: the line.
//   - seen: the entry IDs the lists named so far.
func (p *preferences) mark(line string, seen map[string]bool) {
	if id := line[1:]; !seen[id] {
		seen[id] = true
		p.excluded[id] = line[0] == '-'
	}
}

// prefer takes a line with the ID of a preferred entry. An action after the ID opens the entry
// itself.
//
// Parameters:
//   - line: the line.
//   - seen: the entry IDs the lists named so far.
func (p *preferences) prefer(line string, seen map[string]bool) {
	if id, _, _ := strings.Cut(line, ":"); !seen[id] {
		seen[id] = true
		p.explicit = append(p.explicit, id)
	}
}
