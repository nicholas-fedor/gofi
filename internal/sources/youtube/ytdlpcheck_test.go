// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"os/exec"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errNotOnPath is what the tests' lookups return for a program they do not hold.
var errNotOnPath = errors.New("not on the PATH")

// lookIn returns a lookup that finds only the programs named, under /fake.
//
// Parameters:
//   - names: the programs on the fake PATH.
//
// Returns:
//   - lookFunc: the lookup.
func lookIn(names ...string) lookFunc {
	return func(file string) (string, error) {
		if slices.Contains(names, file) {
			return "/fake/" + file, nil
		}

		return "", errNotOnPath
	}
}

// TestProbe covers what gofi doctor finds: yt-dlp's version and the yt-dlp-ejs it loads, and
// each runtime on the PATH in yt-dlp's order with its version, where QuickJS is found but not
// run, Node 20 is too old and Bun 1.4.2 too new.
func TestProbe(t *testing.T) {
	t.Parallel()

	yt := newFake(t,
		fakeRule{Match: "as=yt-dlp --version", Stdout: "2026.08.19\n"},
		fakeRule{
			Match: "as=yt-dlp --ignore-config --verbose", Exit: 2,
			Stderr: "[debug] yt-dlp version stable@2026.08.19\n" +
				"[debug] Optional libraries: Cryptodome-3.23.0, certifi-2026.07.22, yt_dlp_ejs-0.8.0\n" +
				"yt-dlp: error: You must provide at least one URL.\n",
		},
		fakeRule{Match: "as=deno --version", Stdout: "deno 2.9.7 (stable, release, x86_64-unknown-linux-gnu)\nv8 15.0\n"},
		fakeRule{Match: "as=node --version", Stdout: "v20.11.0\n"},
		fakeRule{Match: "as=bun --version", Stdout: "1.4.2\n"},
	)

	found := probeWith(t.Context(), lookIn("yt-dlp", "deno", "node", "qjs", "bun"), fakeCommand(yt.path))

	require.NoError(t, found.Ytdlp.Err)
	assert.Equal(t, Tool{Err: nil, Path: "/fake/yt-dlp", Version: "2026.08.19"}, found.Ytdlp)
	assert.Equal(t, "0.8.0", found.EJS)

	require.Len(t, found.Runtimes, 4)

	names := make([]string, 0, len(found.Runtimes))
	for _, rt := range found.Runtimes {
		names = append(names, rt.Name+" "+rt.Version)
	}

	assert.Equal(t, []string{"deno 2.9.7", "node 20.11.0", "quickjs ", "bun 1.4.2"}, names)
	assert.False(t, found.Runtimes[0].TooOld())
	assert.True(t, found.Runtimes[1].TooOld())
	assert.False(t, found.Runtimes[2].TooOld(), "an unread version is not too old")
	assert.True(t, found.Runtimes[3].TooNew())
	assert.False(t, found.Runtimes[0].TooNew())
	assert.Len(t, yt.runs(t), 5, "yt-dlp twice and three runtimes once each, QuickJS never")
}

// TestProbeMissing covers a PATH without yt-dlp or any runtime, and a runtime whose --version
// prints nothing gofi reads.
func TestProbeMissing(t *testing.T) {
	t.Parallel()

	found := probeWith(t.Context(), lookIn(), exec.CommandContext)

	require.ErrorIs(t, found.Ytdlp.Err, ErrNoYtdlp)
	assert.Empty(t, found.EJS)
	assert.Empty(t, found.Runtimes)

	yt := newFake(t, fakeRule{Match: "as=yt-dlp --version", Stdout: "2026.08.19\n"},
		fakeRule{Match: "as=yt-dlp", Exit: 2}, fakeRule{Match: "as=node", Stdout: "node, version unknown\n"})

	found = probeWith(t.Context(), lookIn("yt-dlp", "node"), fakeCommand(yt.path))

	assert.Empty(t, found.EJS, "yt-dlp lists no yt-dlp-ejs")
	require.Len(t, found.Runtimes, 1)
	require.ErrorIs(t, found.Runtimes[0].Err, errNoVersion)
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
