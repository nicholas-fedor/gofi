// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browsers

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// firefoxProfile is a profile a profiles.ini names.
type firefoxProfile struct {
	// name is the profile's name, such as default-release.
	name string
	// dir is the profile's folder.
	dir string
}

// localState is the part of a Chromium browser's Local State file that lists its profiles.
type localState struct {
	// Profile holds the profiles.
	Profile localProfiles `json:"profile"`
}

// localProfiles lists a Chromium browser's profiles in its Local State.
type localProfiles struct {
	// InfoCache maps each profile's folder name, such as Profile 1, to what the browser shows of
	// it.
	InfoCache map[string]json.RawMessage `json:"info_cache"` //nolint:tagliatelle // Chromium's own key.
}

// iniSection is one section of an INI file.
type iniSection struct {
	// values are the section's keys and values.
	values map[string]string
	// name is the section's name, such as Profile0.
	name string
}

// What the profile readers read.
const (
	// profilesINI is the file that lists a Firefox profile root's profiles.
	profilesINI = "profiles.ini"
	// localStateFile is the file that lists a Chromium browser's profiles.
	localStateFile = "Local State"
	// preferencesFile is the file every Chromium profile folder has.
	preferencesFile = "Preferences"
	// chromiumDefault is the folder of a Chromium browser's first profile.
	chromiumDefault = "Default"
	// byteOrderMark is the UTF-8 byte order mark a profiles.ini written on Windows may start with.
	byteOrderMark = "\xef\xbb\xbf"
	// maxProfilesFile bounds how much of profiles.ini or Local State is read.
	maxProfilesFile = 8 << 20
)

// safariCookies are the files Safari keeps its cookies in, under the home folder, as yt-dlp
// looks for them (yt_dlp/cookies.py, "_extract_safari_cookies").
var safariCookies = []string{
	"Library/Cookies/Cookies.binarycookies",
	"Library/Containers/com.apple.Safari/Data/Library/Cookies/Cookies.binarycookies",
}

// profiles returns a browser's profile names on this computer, as [NewCookies] takes them.
//
// Parameters:
//   - browser: the browser.
//
// Returns:
//   - []string: the names, the default first, or none for a browser that keeps no named
//     profiles.
//   - bool: whether the browser keeps a profile on this computer.
func (p *Places) profiles(browser string) ([]string, bool) {
	switch familyOf(browser) {
	case familySafari:
		return nil, p.goos == systemMac && slices.ContainsFunc(safariCookies, func(file string) bool {
			return isFile(joinFolder(p.home, file))
		})
	case familyFirefox:
		var names []string

		for _, at := range p.roots(browser) {
			for _, profile := range readProfiles(at.dir) {
				names = appendNew(names, profile.name)
			}
		}

		return names, len(names) > 0
	default:
		return p.chromiumNames(browser)
	}
}

// chromiumNames returns a Chromium browser's profile folders in every folder it keeps them in.
// Opera keeps no named profiles, and its folder alone counts as a profile.
//
// Parameters:
//   - browser: the browser.
//
// Returns:
//   - []string: the profile folders' names, Default first in each folder.
//   - bool: whether the browser keeps a profile on this computer.
func (p *Places) chromiumNames(browser string) ([]string, bool) {
	var names []string

	for _, at := range p.roots(browser) {
		if browser == browserOpera && isDir(at.dir) {
			return nil, true
		}

		for _, folder := range chromiumProfiles(at.dir) {
			names = appendNew(names, folder)
		}
	}

	return names, len(names) > 0
}

// readProfiles reads the profiles a profiles.ini lists, whose folders exist. The profile the
// install opens by default comes first: the one an [Install...] section names, else the one
// marked Default=1, else the first. A missing or unreadable file lists none.
//
// Parameters:
//   - rootDir: the folder holding profiles.ini.
//
// Returns:
//   - []firefoxProfile: the profiles, the default first.
func readProfiles(rootDir string) []firefoxProfile {
	var (
		found    []firefoxProfile
		defaults []string
		marked   string
	)

	for _, section := range readINI(filepath.Join(rootDir, profilesINI)) {
		if strings.HasPrefix(section.name, "Install") && section.values["Default"] != "" {
			defaults = append(defaults, profileDir(rootDir, section.values["Default"], "1"))

			continue
		}

		profile, ok := iniProfile(rootDir, &section)
		if !ok {
			continue
		}

		found = append(found, profile)

		if section.values["Default"] == "1" && marked == "" {
			marked = profile.dir
		}
	}

	return defaultFirst(found, append(defaults, marked))
}

// iniProfile reads a [Profile...] section of a profiles.ini.
//
// Parameters:
//   - rootDir: the folder holding profiles.ini.
//   - section: the section.
//
// Returns:
//   - firefoxProfile: the profile, named by its folder when the section names it not.
//   - bool: whether the section is a profile whose folder exists.
func iniProfile(rootDir string, section *iniSection) (firefoxProfile, bool) {
	path := section.values["Path"]
	if !strings.HasPrefix(section.name, "Profile") || path == "" {
		return firefoxProfile{}, false
	}

	dir := profileDir(rootDir, path, section.values["IsRelative"])
	if !isDir(dir) {
		return firefoxProfile{}, false
	}

	return firefoxProfile{name: cmp.Or(section.values["Name"], filepath.Base(dir)), dir: dir}, true
}

// defaultFirst moves the first profile whose folder one of defaults names to the front.
//
// Parameters:
//   - found: the profiles.
//   - defaults: the folders of the defaults, the strongest first.
//
// Returns:
//   - []firefoxProfile: the profiles, the default first.
func defaultFirst(found []firefoxProfile, defaults []string) []firefoxProfile {
	for _, dir := range defaults {
		i := slices.IndexFunc(found, func(p firefoxProfile) bool { return p.dir == dir })
		if i >= 0 {
			return slices.Concat(found[i:i+1], found[:i], found[i+1:])
		}
	}

	return found
}

// chromiumProfiles lists the profile folders of a Chromium browser's user data folder: the ones
// its Local State lists, else the folders with a Preferences file in them, with Default first.
//
// Parameters:
//   - dir: the user data folder.
//
// Returns:
//   - []string: the profile folders' names, or none for a folder with no profile.
func chromiumProfiles(dir string) []string {
	if !isDir(dir) {
		return nil
	}

	isProfile := func(folder string) bool {
		return folder == filepath.Base(folder) && isFile(filepath.Join(dir, folder, preferencesFile))
	}

	folders := slices.DeleteFunc(localStateFolders(dir), func(folder string) bool { return !isProfile(folder) })
	if len(folders) == 0 {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}

		for _, entry := range entries {
			if isProfile(entry.Name()) {
				folders = append(folders, entry.Name())
			}
		}
	}

	slices.SortFunc(folders, func(first, second string) int {
		switch {
		case first == chromiumDefault:
			return -1
		case second == chromiumDefault:
			return 1
		default:
			return strings.Compare(first, second)
		}
	})

	return folders
}

// localStateFolders reads the profile folders a Chromium browser's Local State lists.
//
// Parameters:
//   - dir: the user data folder.
//
// Returns:
//   - []string: the folders' names, or none for a missing or unreadable file.
func localStateFolders(dir string) []string {
	raw, err := readSmall(filepath.Join(dir, localStateFile))
	if err != nil {
		return nil
	}

	var state localState

	if json.Unmarshal(raw, &state) != nil {
		return nil
	}

	return slices.Collect(maps.Keys(state.Profile.InfoCache))
}

// readINI reads an INI file's sections, in the order it gives them. A missing or unreadable
// file has none.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - []iniSection: the sections.
func readINI(path string) []iniSection {
	raw, err := readSmall(path)
	if err != nil {
		return nil
	}

	var sections []iniSection

	for line := range strings.Lines(string(raw)) {
		line = strings.TrimSpace(strings.TrimPrefix(line, byteOrderMark))

		switch {
		case line == "", strings.HasPrefix(line, ";"), strings.HasPrefix(line, "#"):
			continue
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			sections = append(sections, iniSection{values: map[string]string{}, name: line[1 : len(line)-1]})
		default:
			key, value, ok := strings.Cut(line, "=")
			if ok && len(sections) > 0 {
				sections[len(sections)-1].values[strings.TrimSpace(key)] = strings.TrimSpace(value)
			}
		}
	}

	return sections
}

// profileDir returns the folder a profiles.ini path names.
//
// Parameters:
//   - rootDir: the folder holding profiles.ini.
//   - path: the Path or Default value, written with slashes when relative.
//   - relative: the IsRelative value, which is 0 for an absolute path.
//
// Returns:
//   - string: the folder.
func profileDir(rootDir, path, relative string) string {
	if relative == "0" || filepath.IsAbs(path) {
		return filepath.Clean(path)
	}

	return joinFolder(rootDir, path)
}

// readSmall reads a file of at most 8 MiB.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - []byte: the contents.
//   - error: the open or read failure, or one for a larger file.
func readSmall(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open browser file: %w", err)
	}

	defer func() { _ = file.Close() }()

	raw, err := io.ReadAll(io.LimitReader(file, maxProfilesFile+1))
	if err != nil {
		return nil, fmt.Errorf("read browser file: %w", err)
	}

	if len(raw) > maxProfilesFile {
		return nil, fmt.Errorf("read browser file: %w", io.ErrShortBuffer)
	}

	return raw, nil
}

// appendNew appends a name to a list that does not contain it yet.
//
// Parameters:
//   - names: the list.
//   - name: the name.
//
// Returns:
//   - []string: the list, with name at its end when it was not in it.
func appendNew(names []string, name string) []string {
	if slices.Contains(names, name) {
		return names
	}

	return append(names, name)
}

// isDir reports whether a folder exists.
//
// Parameters:
//   - path: the folder.
//
// Returns:
//   - bool: whether it is a folder.
func isDir(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.IsDir()
}

// isFile reports whether a regular file exists.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - bool: whether it is a regular file.
func isFile(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular()
}
