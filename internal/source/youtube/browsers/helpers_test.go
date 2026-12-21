// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browsers

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// The profiles.ini of a Linux Firefox root with two profiles, whose install opens default-release,
// the second listed, by default.
const linuxProfilesINI = `[Install4F96D1932A9F858E]
Default=abcd.default-release
Locked=1

[Profile1]
Name=Work
IsRelative=1
Path=efgh.work

[Profile0]
Name=default-release
IsRelative=1
Path=abcd.default-release
Default=1

[General]
StartWithLastProfile=1
Version=2
`

// The profiles.ini of a macOS or Windows root, whose profiles live in its Profiles folder. It is as
// Windows writes it, with a byte order mark and CRLF line ends.
const profilesFolderINI = "\xef\xbb\xbf[Profile0]\r\nName=default\r\nIsRelative=1\r\nPath=Profiles/wxyz.default\r\n" +
	"Default=1\r\n\r\n[General]\r\nVersion=2\r\n"

// A Chromium Local State that lists two profiles, out of order.
const localStateJSON = `{"profile":{"info_cache":{"Profile 1":{"name":"Work"},"Default":{"name":"Nick"}}}}`

// testPlaces returns the folders of a computer of one system, whose home is a fresh temporary
// directory, with the XDG config home and the Windows application data under it.
//
// Parameters:
//   - t: the test.
//   - goos: the system, such as "linux".
//
// Returns:
//   - Places: the folders, which are not created yet.
func testPlaces(t *testing.T, goos string) Places {
	t.Helper()

	home := t.TempDir()

	return Places{
		goos: goos, home: home, config: filepath.Join(home, ".config"),
		appData: filepath.Join(home, "AppData", "Roaming"), localAppData: filepath.Join(home, "AppData", "Local"),
	}
}

// writeFile writes a file and the folders it lies in.
//
// Parameters:
//   - t: the test.
//   - path: the file.
//   - content: what it holds.
func writeFile(t *testing.T, path, content string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

// firefoxRoot writes a Linux Firefox profile root at dir, with the Linux profiles.ini above and its
// two profiles, each with a cookie database.
//
// Parameters:
//   - t: the test.
//   - dir: the root.
//
// Returns:
//   - string: the folder of the default profile, default-release.
//   - string: the folder of the Work profile.
func firefoxRoot(t *testing.T, dir string) (string, string) {
	t.Helper()

	writeFile(t, filepath.Join(dir, profilesINI), linuxProfilesINI)

	defaults, work := filepath.Join(dir, "abcd.default-release"), filepath.Join(dir, "efgh.work")
	writeFile(t, filepath.Join(defaults, "cookies.sqlite"), "")
	writeFile(t, filepath.Join(work, "cookies.sqlite"), "")

	return defaults, work
}

// profilesFolderRoot writes a macOS or Windows profile root at dir, with the Windows-written
// profiles.ini above and its profile, which has a cookie database.
//
// Parameters:
//   - t: the test.
//   - dir: the root.
//
// Returns:
//   - string: the profile's folder.
func profilesFolderRoot(t *testing.T, dir string) string {
	t.Helper()

	writeFile(t, filepath.Join(dir, profilesINI), profilesFolderINI)

	profile := filepath.Join(dir, "Profiles", "wxyz.default")
	writeFile(t, filepath.Join(profile, "cookies.sqlite"), "")

	return profile
}

// chromiumRoot writes a Chromium user data folder at dir, with the Local State above and its two
// profiles.
//
// Parameters:
//   - t: the test.
//   - dir: the user data folder.
func chromiumRoot(t *testing.T, dir string) {
	t.Helper()

	writeFile(t, filepath.Join(dir, localStateFile), localStateJSON)

	for _, profile := range []string{chromiumDefault, "Profile 1"} {
		writeFile(t, filepath.Join(dir, profile, preferencesFile), "{}")
		writeFile(t, filepath.Join(dir, profile, "Network", "Cookies"), "")
	}
}
