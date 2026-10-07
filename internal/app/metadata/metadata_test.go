// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package metadata

import (
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setBuild sets Version, CommitSHA and BuildTime for one test and restores them afterwards.
// It runs the one-time version initialization first, so it cannot overwrite the values later.
// Tests that call it change package globals and do not run in parallel.
func setBuild(t *testing.T, version, commitSHA, buildTime string) {
	t.Helper()

	versionOnce.Do(initVersion)

	savedVersion, savedSHA, savedTime := Version, CommitSHA, BuildTime

	t.Cleanup(func() {
		Version, CommitSHA, BuildTime = savedVersion, savedSHA, savedTime
	})

	Version, CommitSHA, BuildTime = version, commitSHA, buildTime
}

// TestInitVersion covers keeping an injected version and filling the default from build info.
// It changes Version, so it does not run in parallel.
func TestInitVersion(t *testing.T) {
	setBuild(t, "v9.9.9", "", "")

	initVersion()
	assert.Equal(t, "v9.9.9", Version, "an injected version is kept")

	Version = DefaultVersion

	initVersion()
	assert.NotEmpty(t, Version, "the default is kept or replaced by the module version")
}

// TestString covers the version with and without a commit. It changes package globals, so it
// does not run in parallel.
func TestString(t *testing.T) {
	// tests lists the commit SHA for each case and the string String returns.
	tests := []struct {
		name      string
		commitSHA string
		want      string
	}{
		{name: "version only", want: "v1.2.3"},
		{name: "with commit", commitSHA: "abc123", want: "v1.2.3 (abc123)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setBuild(t, "v1.2.3", tt.commitSHA, "")

			assert.Equal(t, tt.want, String())
		})
	}
}

// TestGetGoVersion covers reading the toolchain version from the test binary's build info.
func TestGetGoVersion(t *testing.T) {
	t.Parallel()

	assert.Equal(t, runtime.Version(), GetGoVersion())
}

// TestConvertToLocal covers empty, unparsable and RFC 3339 timestamps.
func TestConvertToLocal(t *testing.T) {
	t.Parallel()

	const stamp = "2025-01-15T12:00:00Z"

	parsed, err := time.Parse(time.RFC3339, stamp)
	require.NoError(t, err)

	// tests lists each input timestamp and the text ConvertToLocal returns.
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

			assert.Equal(t, tt.want, ConvertToLocal(tt.in))
		})
	}
}

// TestGetInfo covers the structured info with and without the optional build fields. It
// changes package globals, so it does not run in parallel.
func TestGetInfo(t *testing.T) {
	// tests lists the optional build fields for each case and the build time GetInfo
	// reports.
	tests := []struct {
		name      string
		commitSHA string
		buildTime string
		wantTime  string
	}{
		{name: "bare"},
		{
			name:      "full",
			commitSHA: "abc123",
			buildTime: "2025-01-15T12:00:00Z",
			wantTime:  ConvertToLocal("2025-01-15T12:00:00Z"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setBuild(t, "v1.2.3", tt.commitSHA, tt.buildTime)

			assert.Equal(t, VersionInfo{
				Name:      Name,
				Version:   "v1.2.3",
				CommitSHA: tt.commitSHA,
				BuildTime: tt.wantTime,
				GoVersion: GetGoVersion(),
				OS:        runtime.GOOS,
				Arch:      runtime.GOARCH,
			}, GetInfo())
		})
	}
}
