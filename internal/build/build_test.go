// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package build

import (
	"os"
	"regexp"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setBuild stamps the build values for one test and restores them after it.
//
// Parameters:
//   - t: the test.
//   - stampVersion: the version.
//   - stampCommit: the commit.
//   - stampDate: the build date.
func setBuild(t *testing.T, stampVersion, stampCommit, stampDate string) {
	t.Helper()

	resolved.Do(resolve)

	savedVersion, savedCommit, savedDate := version, commit, date

	t.Cleanup(func() {
		version, commit, date = savedVersion, savedCommit, savedDate
	})

	version, commit, date = stampVersion, stampCommit, stampDate
}

// TestResolve keeps a stamped version and replaces only the default.
func TestResolve(t *testing.T) {
	setBuild(t, "v9.9.9", "", "")

	resolve()
	assert.Equal(t, "v9.9.9", version, "a stamped version is kept")

	version = defaultVersion

	resolve()
	assert.NotEmpty(t, version, "the default is kept or replaced by the module version")
}

// TestVersion returns the stamped version.
func TestVersion(t *testing.T) {
	setBuild(t, "v1.2.3", "", "")

	assert.Equal(t, "v1.2.3", Version())
}

// TestUserAgent names gofi and the version.
func TestUserAgent(t *testing.T) {
	setBuild(t, "v1.2.3", "", "")

	assert.Equal(t, "gofi/v1.2.3", UserAgent())
}

// TestRead describes a bare and a fully stamped build.
func TestRead(t *testing.T) {
	// tests lists stamps with the build time Read shows.
	tests := []struct {
		name     string
		commit   string
		date     string
		wantTime string
	}{
		{name: "bare"},
		{
			name: "full", commit: "abc123", date: "2025-01-15T12:00:00Z",
			wantTime: localTime("2025-01-15T12:00:00Z"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setBuild(t, "v1.2.3", tt.commit, tt.date)

			assert.Equal(t, Info{
				Name: Name, Version: "v1.2.3", CommitSHA: tt.commit, BuildTime: tt.wantTime,
				GoVersion: goVersion(), OS: runtime.GOOS, Arch: runtime.GOARCH,
			}, Read())
		})
	}
}

// TestInfoString shows the commit only when known.
func TestInfoString(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "gofi v1.2.3", Info{Name: Name, Version: "v1.2.3"}.String())
	assert.Equal(t, "gofi v1.2.3 (abc123)", Info{Name: Name, Version: "v1.2.3", CommitSHA: "abc123"}.String())
}

// TestGoVersion reports the toolchain that built the test binary.
func TestGoVersion(t *testing.T) {
	t.Parallel()

	assert.Equal(t, runtime.Version(), goVersion())
}

// TestLocalTime shows a parsed stamp in local time and leaves anything else as it is.
func TestLocalTime(t *testing.T) {
	t.Parallel()

	const stamp = "2025-01-15T12:00:00Z"

	parsed, err := time.Parse(time.RFC3339, stamp)
	require.NoError(t, err)

	// tests lists stamps with the text each is shown as.
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "unparsable", in: "yesterday", want: "yesterday"},
		{name: "rfc3339", in: stamp, want: parsed.In(time.Local).Format("2006-01-02 15:04:05 MST")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, localTime(tt.in))
		})
	}
}

// TestLinkerTargets keeps the ldflags of the install and release builds on the variables the linker
// must set, since the linker reports no error for a wrong -X target and leaves the version at dev.
func TestLinkerTargets(t *testing.T) {
	t.Parallel()

	const pkg = `github\.com/nicholas-fedor/gofi/internal/build`

	// files lists the build files and the pattern of the -X targets each spells out.
	files := []struct {
		path    string
		pattern string
	}{
		{path: "../../Taskfile.yml", pattern: `\{\{\.BUILD\}\}\.(\w+)=`},
		{path: "../../build/goreleaser/goreleaser.yaml", pattern: pkg + `\.(\w+)=`},
	}

	for _, file := range files {
		t.Run(file.path, func(t *testing.T) {
			t.Parallel()

			raw, err := os.ReadFile(file.path)
			require.NoError(t, err)

			var targets []string
			for _, match := range regexp.MustCompile(file.pattern).FindAllStringSubmatch(string(raw), -1) {
				targets = append(targets, match[1])
			}

			slices.Sort(targets)
			assert.Equal(t, []string{"commit", "date", "version"}, targets)
		})
	}

	raw, err := os.ReadFile("../../Taskfile.yml")
	require.NoError(t, err)
	assert.Regexp(t, `BUILD: `+pkg+`\n`, string(raw), "the Taskfile names the build package")
}
