// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/adrg/xdg"
)

// Dirs are where the finder looks, as the XDG Base Directory Specification names them.
type Dirs struct {
	// Path is where programs are looked for, as PATH holds it.
	Path string
	// Config are the config folders, XDG_CONFIG_HOME first, then XDG_CONFIG_DIRS.
	Config []string
	// Data are the data folders, XDG_DATA_HOME first, then XDG_DATA_DIRS.
	Data []string
	// SystemData are the system data folders, XDG_DATA_DIRS, which hold the distribution's
	// lists.
	SystemData []string
	// Desktops are the current desktops, as XDG_CURRENT_DESKTOP lists them.
	Desktops []string
}

// Finder finds the installed terminals and the one the user prefers.
type Finder struct {
	// dirs are where it looks.
	dirs Dirs
}

// preferences are what the xdg-terminals.list files say.
type preferences struct {
	// execArgs are the execution arguments of terminals whose entries name none, by entry ID.
	execArgs map[string]string
	// excluded are the entries left out of the fallback, by entry ID.
	excluded map[string]bool
	// explicit are the preferred entries, in order.
	explicit []string
}

// The lists and the defaults.
const (
	// listName is the name of the preference list, which a desktop's name and a dash may start.
	listName = "xdg-terminals.list"
	// listDir is the subfolder of a data folder that holds a distribution's lists.
	listDir = "xdg-terminal-exec"
	// execArgDirective sets the execution argument of a terminal whose entry names none.
	execArgDirective = "/execarg_default:"
	// defaultExecArg is the execution argument of a terminal without one of its own.
	defaultExecArg = "-e"
	// executableBits are the mode bits of a file anyone may run.
	executableBits = 0o111
)

// errNotFound is returned when no terminal is found, or the program asked for is not.
var errNotFound = errors.New("terminal not found")

// knownExecArgs are the execution arguments of terminals whose entries name none yet. They are
// the ones the reference implementation of the specification includes, and WezTerm's, whose
// start command takes a program after "--".
var knownExecArgs = map[string]string{
	"com.raggesilver.BlackBox.desktop": "-c", "contour.desktop": "execute", "deepin-terminal.desktop": "-x",
	"io.elementary.terminal.desktop": "-x", "org.codeberg.dnkl.foot.desktop": "--",
	"org.gnome.Terminal.desktop": "--", "kitty.desktop": "--", "mate-terminal.desktop": "-x",
	"roxterm.desktop": "-x", "terminator.desktop": "-x", "xfce4-terminal.desktop": "-x",
	"org.wezfurlong.wezterm.desktop": "--",
}

// knownExcluded are the entries the reference implementation leaves out of the fallback: ones
// that open no command, or are clients of a server that may not run.
var knownExcluded = []string{
	"org.kde.yakuake.desktop", "kitty-open.desktop", "foot-server.desktop", "footclient.desktop",
}

// NewFinder returns a finder that looks in the folders it is given.
//
// Parameters:
//   - dirs: where it looks.
//
// Returns:
//   - *Finder: the finder.
func NewFinder(dirs *Dirs) *Finder {
	return &Finder{dirs: *dirs}
}

// Default returns the terminal the user prefers.
//
// That is the first installed one the preference lists name. Otherwise it picks from the terminals
// for the current desktop, the current desktop's own first, then by name.
//
// Returns:
//   - Entry: the terminal.
//   - error: a not-found failure when no terminal is installed.
func (f *Finder) Default() (Entry, error) {
	prefs := f.preferences()
	entries := f.entries()

	for _, id := range prefs.explicit {
		entry, ok := entries[id]
		if ok && entry.isTerminal() && f.installed(&entry) {
			entry.execArg = execArgOf(&entry, &prefs)

			return entry, nil
		}
	}

	for _, entry := range f.nativeFirst(f.fallback(entries, &prefs)) {
		if entry.showsIn(f.dirs.Desktops) {
			return entry, nil
		}
	}

	return Entry{}, errNotFound
}

// Find returns the installed terminal of an entry ID.
//
// Parameters:
//   - id: the entry ID, such as kitty.desktop.
//
// Returns:
//   - Entry: the terminal.
//   - error: a not-found failure when no installed terminal has the ID.
func (f *Finder) Find(id string) (Entry, error) {
	entry, ok := f.entries()[id]
	if !ok || !entry.isTerminal() || !f.installed(&entry) {
		return Entry{}, fmt.Errorf("%w: %s", errNotFound, id)
	}

	prefs := f.preferences()

	entry.execArg = execArgOf(&entry, &prefs)

	return entry, nil
}

// Terminals returns the installed terminals the fallback may pick, as a list to choose from, by
// name.
//
// Returns:
//   - []Entry: the terminals.
func (f *Finder) Terminals() []Entry {
	prefs := f.preferences()

	return f.fallback(f.entries(), &prefs)
}

// Which returns the absolute path of a program: the name itself when it has a folder, or the
// first runnable file of that name on the search path.
//
// Parameters:
//   - name: the program, such as "konsole" or "/usr/bin/konsole".
//
// Returns:
//   - string: the program's absolute path.
//   - error: a not-found failure when no runnable file has the name.
func (f *Finder) Which(name string) (string, error) {
	if strings.ContainsRune(name, filepath.Separator) {
		abs, err := filepath.Abs(name)
		if err == nil && runnable(abs) {
			return abs, nil
		}

		return "", fmt.Errorf("%w: %s", errNotFound, name)
	}

	for _, dir := range filepath.SplitList(f.dirs.Path) {
		candidate := filepath.Join(dir, name)
		if filepath.IsAbs(dir) && runnable(candidate) {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("%w: %s", errNotFound, name)
}

// entries reads every desktop entry of the data folders that parses, by ID. When two folders
// have an entry of the same ID, the entry of the folder that comes first is used.
//
// Returns:
//   - map[string]Entry: the entries.
func (f *Finder) entries() map[string]Entry {
	entries := map[string]Entry{}

	for _, dir := range f.dirs.Data {
		root := filepath.Join(dir, "applications")

		//nolint:errcheck // A folder that cannot be read holds no entries.
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(path, ".desktop") {
				addEntry(entries, root, path)
			}

			return nil
		})
	}

	return entries
}

// fallback returns the terminals the fallback may pick: installed and not excluded, by name.
//
// Parameters:
//   - entries: the entries by ID.
//   - prefs: the preferences.
//
// Returns:
//   - []Entry: the terminals, in order.
func (f *Finder) fallback(entries map[string]Entry, prefs *preferences) []Entry {
	terminals := []Entry{}

	for id, entry := range entries {
		if !prefs.excluded[id] && entry.isTerminal() && f.installed(&entry) {
			entry.execArg = execArgOf(&entry, prefs)
			terminals = append(terminals, entry)
		}
	}

	slices.SortFunc(terminals, func(a, b Entry) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})

	return terminals
}

// installed reports whether an entry's programs are installed: its TryExec program, when it has
// one, and the program its Exec starts.
//
// Parameters:
//   - entry: the entry.
//
// Returns:
//   - bool: whether they are.
func (f *Finder) installed(entry *Entry) bool {
	if entry.TryExec != "" {
		_, err := f.Which(entry.TryExec)
		if err != nil {
			return false
		}
	}

	_, err := f.Which(entry.Exec[0])

	return err == nil
}

// native reports whether an entry is one of the current desktop's own, as its categories say.
//
// Parameters:
//   - entry: the entry.
//
// Returns:
//   - bool: whether it is.
func (f *Finder) native(entry *Entry) bool {
	return slices.ContainsFunc(f.dirs.Desktops, func(desktop string) bool {
		return containsFold(entry.Categories, desktop)
	})
}

// nativeFirst puts the current desktop's own terminals first. The order is otherwise unchanged.
//
// Parameters:
//   - terminals: the terminals.
//
// Returns:
//   - []Entry: the terminals, reordered in place.
func (f *Finder) nativeFirst(terminals []Entry) []Entry {
	slices.SortStableFunc(terminals, func(a, b Entry) int {
		return cmp.Compare(f.rank(&a), f.rank(&b))
	})

	return terminals
}

// rank returns 0 for the current desktop's own terminal and 1 for any other.
//
// Parameters:
//   - entry: the terminal.
//
// Returns:
//   - int: its rank.
func (f *Finder) rank(entry *Entry) int {
	if f.native(entry) {
		return 0
	}

	return 1
}

// addEntry reads the desktop entry at path under root into entries, unless an entry of its ID
// is there already or it does not parse. Its ID is its path under root, with dashes for the
// folders.
//
// Parameters:
//   - entries: the entries by ID.
//   - root: the applications folder.
//   - path: the entry's file.
func addEntry(entries map[string]Entry, root, path string) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return
	}

	id := strings.ReplaceAll(rel, string(filepath.Separator), "-")
	if _, seen := entries[id]; seen {
		return
	}

	entry, err := readEntry(id, path)
	if err == nil {
		entries[id] = entry
	}
}

// readEntry reads a desktop entry file.
//
// Parameters:
//   - id: the entry's ID.
//   - path: the file.
//
// Returns:
//   - Entry: the entry.
//   - error: the read or parse failure.
func readEntry(id, path string) (Entry, error) {
	file, err := os.Open(path)
	if err != nil {
		return Entry{}, fmt.Errorf("open %s: %w", id, err)
	}

	defer func() { _ = file.Close() }()

	return parseEntry(id, file)
}

// runnable reports whether path is a regular file anyone may run.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - bool: whether it is runnable.
func runnable(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&fs.FileMode(executableBits) != 0
}

// SystemDirs returns the folders of this session: the XDG folders, the desktops
// XDG_CURRENT_DESKTOP names, and PATH.
//
// Returns:
//   - *Dirs: the folders.
func SystemDirs() *Dirs {
	desktops := []string{}

	for desktop := range strings.SplitSeq(os.Getenv("XDG_CURRENT_DESKTOP"), ":") {
		if desktop != "" {
			desktops = append(desktops, desktop)
		}
	}

	return &Dirs{
		Path:       os.Getenv("PATH"),
		Config:     append([]string{xdg.ConfigHome}, xdg.ConfigDirs...),
		Data:       append([]string{xdg.DataHome}, xdg.DataDirs...),
		SystemData: slices.Clone(xdg.DataDirs),
		Desktops:   desktops,
	}
}
