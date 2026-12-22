// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// world is a system of XDG folders and programs for a finder to look in.
type world struct {
	// dirs are the finder's folders.
	dirs Dirs
	// bin holds the programs.
	bin string
	// home is the user's config and data.
	home string
	// system is the system's config and data.
	system string
}

// newWorld returns empty user and system folders on the KDE desktop. It skips the test on Windows,
// which has neither desktop entries nor files marked as programs.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *world: the world.
func newWorld(t *testing.T) *world {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("Windows has no desktop entries")
	}

	root := t.TempDir()
	w := &world{bin: filepath.Join(root, "bin"), home: filepath.Join(root, "home"), system: filepath.Join(root, "sys")}

	require.NoError(t, os.MkdirAll(w.bin, 0o700))

	w.dirs = Dirs{
		Path:       "relative:" + w.bin,
		Config:     []string{filepath.Join(w.home, "config"), filepath.Join(w.system, "config")},
		Data:       []string{filepath.Join(w.home, "data"), filepath.Join(w.system, "data")},
		SystemData: []string{filepath.Join(w.system, "data")},
		Desktops:   []string{"KDE"},
	}

	return w
}

// program installs a runnable program.
//
// Parameters:
//   - t: the test.
//   - name: the program's name.
func (w *world) program(t *testing.T, name string) {
	t.Helper()

	require.NoError(t, os.WriteFile(filepath.Join(w.bin, name), []byte("#!/bin/sh\n"), 0o700))
}

// entry writes a terminal's desktop entry into a data folder, its program installed.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data folder.
//   - id: the entry's ID.
//   - program: the program the entry runs.
//   - extra: more lines for the entry.
func (w *world) entry(t *testing.T, dataDir, id, program, extra string) {
	t.Helper()

	w.program(t, program)

	categories := "Categories=System;TerminalEmulator;\n"
	if strings.Contains(extra, "Categories=") {
		categories = ""
	}

	w.file(t, filepath.Join(dataDir, "applications", id),
		"[Desktop Entry]\nType=Application\nName="+program+"\nExec="+program+"\n"+categories+extra)
}

// file writes a file, making its folder.
//
// Parameters:
//   - t: the test.
//   - path: the file's path.
//   - text: its contents.
func (w *world) file(t *testing.T, path, text string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
}

// finder returns a finder of the world.
//
// Returns:
//   - *Finder: the finder.
func (w *world) finder() *Finder {
	return NewFinder(&w.dirs)
}

// ids returns the IDs of entries.
//
// Parameters:
//   - entries: the entries.
//
// Returns:
//   - []string: the IDs, in order.
func ids(entries []Entry) []string {
	out := make([]string, 0, len(entries))

	for _, entry := range entries {
		out = append(out, entry.ID)
	}

	return out
}

// TestDefaultFallback covers a system without a list:
//   - the current desktop's own terminal first and then the others by name.
//   - a terminal for other desktops alone, or without its program, left out.
//   - none at all.
func TestDefaultFallback(t *testing.T) {
	t.Parallel()

	w := newWorld(t)

	_, err := w.finder().Default()
	require.ErrorIs(t, err, errNotFound)

	sys := w.dirs.Data[1]
	w.entry(t, sys, "alacritty.desktop", "alacritty", "")
	w.entry(t, sys, "org.kde.konsole.desktop", "konsole", "Categories=Qt;KDE;System;TerminalEmulator;\n")
	w.entry(t, sys, "gnome.desktop", "kgx", "OnlyShowIn=GNOME;\n")
	w.file(t, filepath.Join(sys, "applications", "gone.desktop"),
		"[Desktop Entry]\nType=Application\nExec=gone\nCategories=TerminalEmulator;\n")
	w.entry(t, sys, "tried.desktop", "tried", "TryExec=missing\n")
	w.entry(t, sys, "kitty-open.desktop", "kitty", "")

	def, err := w.finder().Default()
	require.NoError(t, err)
	assert.Equal(t, "org.kde.konsole.desktop", def.ID)

	assert.Equal(t, []string{"alacritty.desktop", "gnome.desktop", "org.kde.konsole.desktop"}, ids(w.finder().Terminals()))
}

// TestDefaultLists covers the preference lists:
//   - a desktop's list before the general one.
//   - the user's before the system's.
//   - a distribution's list in its data folder.
//   - an entry not installed skipped.
//   - the - and + lines in the fallback.
//   - the execution argument directive.
func TestDefaultLists(t *testing.T) {
	t.Parallel()

	w := newWorld(t)
	sys := w.dirs.Data[1]

	for _, id := range []string{"a.desktop", "b.desktop", "c.desktop", "d.desktop"} {
		w.entry(t, sys, id, id[:1], "")
	}

	w.entry(t, sys, "kitty-open.desktop", "kitty", "")

	w.file(t, filepath.Join(w.dirs.Config[0], "xdg-terminals.list"), "# user\nb.desktop\n")
	w.file(t, filepath.Join(w.dirs.Config[0], "kde-xdg-terminals.list"), "missing.desktop\nc.desktop:new-window\n")

	def, err := w.finder().Default()
	require.NoError(t, err)
	assert.Equal(t, "c.desktop", def.ID, "the desktop's list comes first, its missing entry skipped")

	require.NoError(t, os.Remove(filepath.Join(w.dirs.Config[0], "kde-xdg-terminals.list")))
	require.NoError(t, os.Remove(filepath.Join(w.dirs.Config[0], "xdg-terminals.list")))

	w.file(t, filepath.Join(sys, listDir, listName), "-a.desktop\n+kitty-open.desktop\n/execarg_default:d.desktop:-x\n/unknown\nd.desktop\n")

	def, err = w.finder().Default()
	require.NoError(t, err)
	assert.Equal(t, "d.desktop", def.ID)
	assert.Equal(t, "-x", def.commandArg())

	assert.Equal(t, []string{"b.desktop", "c.desktop", "d.desktop", "kitty-open.desktop"}, ids(w.finder().Terminals()))
}

// TestEntries covers where entries come from. The user's data comes before the system's for the
// same ID, and an entry in a subfolder has the subfolder in its ID.
func TestEntries(t *testing.T) {
	t.Parallel()

	w := newWorld(t)
	w.entry(t, w.dirs.Data[1], "same.desktop", "systemterm", "")
	w.entry(t, w.dirs.Data[0], "same.desktop", "userterm", "")
	w.entry(t, w.dirs.Data[1], "vendor/sub.desktop", "subterm", "")
	w.file(t, filepath.Join(w.dirs.Data[1], "applications", "broken.desktop"), "[Desktop Entry]\nName=no exec\n")

	same, err := w.finder().Find("same.desktop")
	require.NoError(t, err)
	assert.Equal(t, "userterm", same.Name)

	_, err = w.finder().Find("vendor-sub.desktop")
	require.NoError(t, err)

	_, err = w.finder().Find("broken.desktop")
	require.ErrorIs(t, err, errNotFound)
}

// TestCommand covers the command lines of terminals:
//   - the app ID and title in one argument or two.
//   - an execution argument named, known, defaulted, or empty.
//   - a program not installed.
func TestCommand(t *testing.T) {
	t.Parallel()

	w := newWorld(t)
	sys := w.dirs.Data[1]
	w.entry(t, sys, "kitty.desktop", "kitty", "X-TerminalArgAppId=--class\nX-TerminalArgTitle=--title=\n")
	w.entry(t, sys, "org.wezfurlong.wezterm.desktop", "wezterm", "")
	w.entry(t, sys, "xterm.desktop", "xterm", "")
	w.entry(t, sys, "foot.desktop", "foot", "X-TerminalArgExec=\n")

	// tests lists each terminal with the command line that runs gofi in it.
	tests := map[string][]string{
		"kitty.desktop":                  {"kitty", "--class", "gofi", "--title=gofi", "--", "/opt/gofi"},
		"org.wezfurlong.wezterm.desktop": {"wezterm", "--", "/opt/gofi"},
		"xterm.desktop":                  {"xterm", "-e", "/opt/gofi"},
		"foot.desktop":                   {"foot", "/opt/gofi"},
	}

	for id, want := range tests {
		entry, err := w.finder().Find(id)
		require.NoError(t, err, id)

		cmd, err := w.finder().Command(&entry, "gofi", "gofi", []string{"/opt/gofi"})
		require.NoError(t, err, id)

		want[0] = filepath.Join(w.bin, want[0])
		assert.Equal(t, want, cmd, id)
	}

	gone := Entry{Exec: []string{"gone"}}
	_, err := w.finder().Command(&gone, "gofi", "gofi", nil)
	require.ErrorIs(t, err, errNotFound)
}

// TestWhich covers finding a program by its own path and on the search path, and not finding one.
func TestWhich(t *testing.T) {
	t.Parallel()

	w := newWorld(t)
	w.program(t, "konsole")
	w.file(t, filepath.Join(w.bin, "notes"), "")

	got, err := w.finder().Which("konsole")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(w.bin, "konsole"), got)

	got, err = w.finder().Which(filepath.Join(w.bin, "konsole"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(w.bin, "konsole"), got)

	for _, name := range []string{"notes", "missing", filepath.Join(w.bin, "missing")} {
		_, err = w.finder().Which(name)
		require.ErrorIs(t, err, errNotFound, name)
	}
}
