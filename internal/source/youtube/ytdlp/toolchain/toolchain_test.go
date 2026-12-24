// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toolchain

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errProbe is why a tool of the tests did not run.
var errProbe = errors.New("exit status 1")

// workingRuntimes returns a JavaScript runtime that yt-dlp supports.
//
// Returns:
//   - []Runtime: Deno.
func workingRuntimes() []Runtime {
	return []Runtime{{Err: nil, Name: "deno", Path: "/usr/bin/deno", Version: "2.9.7", Min: "2.3.0", Max: ""}}
}

// TestHealth covers how yt-dlp is doing for what a probe found. Of several troubles, the one to fix first
// comes back.
func TestHealth(t *testing.T) {
	t.Parallel()

	installed := Tool{Err: nil, Path: "/usr/bin/yt-dlp", Version: "2026.08.19"}
	recent := []Runtime{{Name: "bun", Version: "1.4.2", Min: "1.2.11", Max: "1.3.14"}}

	// tests are what a probe found with the health it means.
	for name, tt := range map[string]struct {
		found Toolchain
		want  Health
	}{
		"found": {found: Toolchain{Ytdlp: installed, Runtimes: workingRuntimes()}, want: Found},
		"proved": {
			found: Toolchain{Ytdlp: installed, Runtimes: workingRuntimes(), Proved: true}, want: Proved,
		},
		"missing": {
			found: Toolchain{Ytdlp: Tool{Err: ErrNoYtdlp}, Runtimes: workingRuntimes(), Failure: errProbe}, want: Missing,
		},
		"does not run": {
			found: Toolchain{Ytdlp: Tool{Err: errProbe, Path: "/usr/bin/yt-dlp"}, Runtimes: workingRuntimes()}, want: Failed,
		},
		"last run failed": {
			found: Toolchain{Ytdlp: installed, Runtimes: workingRuntimes(), Outdated: true, Failure: errProbe}, want: Failed,
		},
		"no runtime": {found: Toolchain{Ytdlp: installed, Outdated: true, Proved: true}, want: NoRuntime},
		"no runtime, last run failed": {
			found: Toolchain{Ytdlp: installed, Failure: errProbe}, want: NoRuntime,
		},
		"does not run, no runtime": {
			found: Toolchain{Ytdlp: Tool{Err: errProbe, Path: "/usr/bin/yt-dlp"}}, want: Failed,
		},
		"out of date":     {found: Toolchain{Ytdlp: installed, Runtimes: recent, Outdated: true, Proved: true}, want: Outdated},
		"runtime too new": {found: Toolchain{Ytdlp: installed, Runtimes: recent, Proved: true}, want: RuntimeTooNew},
	} {
		assert.Equal(t, tt.want, tt.found.Health(), name)
	}
}

// TestRuntime covers the runtime yt-dlp uses. One that is too old or whose version gofi could not read is
// passed over, and one newer than yt-dlp knows is not.
func TestRuntime(t *testing.T) {
	t.Parallel()

	old := Runtime{Name: "deno", Version: "2.2.0", Min: "2.3.0"}
	broken := Runtime{Name: "node", Err: errProbe, Min: "22.0.0"}
	recent := Runtime{Name: "bun", Version: "1.4.2", Min: "1.2.11", Max: "1.3.14"}

	assert.Nil(t, (&Toolchain{Runtimes: []Runtime{old, broken}}).Runtime())

	used := (&Toolchain{Runtimes: []Runtime{old, broken, recent}}).Runtime()
	require.NotNil(t, used)
	assert.Equal(t, "bun", used.Name)
}

// TestRuntimeString covers a runtime's name with its version, and alone without one.
func TestRuntimeString(t *testing.T) {
	t.Parallel()

	// tests are runtimes with how each prints.
	for name, tt := range map[string]struct {
		want    string
		runtime Runtime
	}{
		"with a version":    {runtime: Runtime{Name: "deno", Version: "2.9.7"}, want: "deno 2.9.7"},
		"without a version": {runtime: Runtime{Name: "quickjs"}, want: "quickjs"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.runtime.String())
		})
	}
}

// TestCompareVersions covers comparing dotted versions number by number.
func TestCompareVersions(t *testing.T) {
	t.Parallel()

	// cases lists two versions with how the first compares to the second.
	cases := []struct {
		left, right string
		sign        int
	}{
		{left: "2.9.7", right: "2.3.0", sign: 1},
		{left: "22.0.0", right: "22.0.0", sign: 0},
		{left: "20.11.0", right: "22.0.0", sign: -1},
		{left: "1.3.14", right: "1.3.9", sign: 1},
		{left: "1.2", right: "1.2.0", sign: 0},
		{left: "2.3.0-rc1", right: "2.3.0", sign: 0},
	}

	for _, tc := range cases {
		got := compareVersions(tc.left, tc.right)

		switch {
		case tc.sign > 0:
			assert.Positive(t, got, "%s > %s", tc.left, tc.right)
		case tc.sign < 0:
			assert.Negative(t, got, "%s < %s", tc.left, tc.right)
		default:
			assert.Zero(t, got, "%s = %s", tc.left, tc.right)
		}
	}
}
