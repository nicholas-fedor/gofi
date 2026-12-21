// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browsers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestReadProfiles covers reading a profiles.ini:
//   - the default profile of the install first, then the one marked Default=1, then the first.
//   - an absolute path.
//   - a Windows file with its byte order mark, CRLF line ends, and Profiles folder.
//   - a profile whose folder is gone.
//   - a missing file.
func TestReadProfiles(t *testing.T) {
	t.Parallel()

	t.Run("install default first", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		defaults, work := firefoxRoot(t, dir)

		assert.Equal(t, []firefoxProfile{{name: "default-release", dir: defaults}, {name: "Work", dir: work}},
			readProfiles(dir))
	})

	t.Run("marked default, then the first", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "a", "prefs.js"), "")
		writeFile(t, filepath.Join(dir, "b", "prefs.js"), "")
		writeFile(t, filepath.Join(dir, profilesINI), "; comment\n[Profile0]\nName=A\nPath=a\n\n"+
			"[Profile1]\nName=B\nPath=b\nDefault=1\n")

		assert.Equal(t, []string{"B", "A"}, profileNames(readProfiles(dir)))

		writeFile(t, filepath.Join(dir, profilesINI), "[Profile0]\nName=A\nPath=a\n[Profile1]\nName=B\nPath=b\n")
		assert.Equal(t, []string{"A", "B"}, profileNames(readProfiles(dir)))
	})

	t.Run("absolute, unnamed and missing folders", func(t *testing.T) {
		t.Parallel()

		dir, elsewhere := t.TempDir(), t.TempDir()
		writeFile(t, filepath.Join(elsewhere, "prefs.js"), "")
		writeFile(t, filepath.Join(dir, "unnamed.x", "prefs.js"), "")
		writeFile(t, filepath.Join(dir, profilesINI), "[Profile0]\nName=Away\nIsRelative=0\nPath="+elsewhere+
			"\n[Profile1]\nName=Gone\nPath=gone.x\n[Profile2]\nPath=unnamed.x\n[Profile3]\nName=NoPath\n")

		profiles := readProfiles(dir)
		assert.Equal(t, []string{"Away", "unnamed.x"}, profileNames(profiles))
		assert.Equal(t, elsewhere, profiles[0].dir)
	})

	t.Run("windows file", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		profile := profilesFolderRoot(t, dir)

		assert.Equal(t, []firefoxProfile{{name: "default", dir: profile}}, readProfiles(dir))
	})

	t.Run("no file", func(t *testing.T) {
		t.Parallel()

		assert.Empty(t, readProfiles(t.TempDir()))
	})
}

// TestChromiumProfiles covers listing a Chromium browser's profiles:
//   - from its Local State, with Default first.
//   - from the folders that hold Preferences when Local State is missing or names none.
//   - Opera's folder alone.
//   - a missing folder.
func TestChromiumProfiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	chromiumRoot(t, dir)

	assert.Equal(t, []string{"Default", "Profile 1"}, chromiumProfiles(dir))

	bare := t.TempDir()
	writeFile(t, filepath.Join(bare, "Profile 3", preferencesFile), "{}")
	writeFile(t, filepath.Join(bare, "Crashpad", "settings.dat"), "")
	writeFile(t, filepath.Join(bare, localStateFile), `{"profile":{"info_cache":{"../escape":{}}}}`)

	assert.Equal(t, []string{"Profile 3"}, chromiumProfiles(bare), "Local State names no profile folder that exists")

	writeFile(t, filepath.Join(bare, localStateFile), "not json")
	assert.Equal(t, []string{"Profile 3"}, chromiumProfiles(bare), "an unreadable Local State")

	empty := t.TempDir()
	assert.Empty(t, chromiumProfiles(empty), "a folder with no profile")
	assert.Empty(t, chromiumProfiles(filepath.Join(empty, "missing")))

	where := testPlaces(t, "linux")
	require.NoError(t, os.MkdirAll(filepath.Join(where.config, "opera"), 0o700))

	names, ok := where.chromiumNames(browserOpera)
	assert.True(t, ok, "Opera keeps no named profiles, so its folder counts")
	assert.Empty(t, names)

	_, ok = where.chromiumNames(browserVivaldi)
	assert.False(t, ok)
}

// TestReadSmall covers refusing a browser file larger than gofi reads.
func TestReadSmall(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), localStateFile)
	writeFile(t, path, strings.Repeat("x", maxProfilesFile+1))

	_, err := readSmall(path)
	require.Error(t, err)

	_, err = readSmall(filepath.Join(t.TempDir(), "missing"))
	require.Error(t, err)
}

// profileNames returns the names of profiles.
//
// Parameters:
//   - profiles: the profiles.
//
// Returns:
//   - []string: their names, in order.
func profileNames(profiles []firefoxProfile) []string {
	names := make([]string, 0, len(profiles))
	for _, profile := range profiles {
		names = append(names, profile.name)
	}

	return names
}
