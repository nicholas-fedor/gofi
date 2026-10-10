// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestArgs covers every argument list that reaches YouTube: the user's configuration is
// ignored, every runtime is enabled, and the link or search term comes last, after "--", so a
// query that starts with a dash never reads as an option.
func TestArgs(t *testing.T) {
	t.Parallel()

	// cases lists each argument list with the link or term it ends with.
	cases := []struct {
		name string
		args []string
		last string
	}{
		{name: "search", args: searchArgs("-x --exec rm", 10), last: "ytsearch10:-x --exec rm"},
		{
			name: "playlist search", args: playlistSearchArgs("night drive", 5),
			last: "https://www.youtube.com/results?search_query=night+drive&sp=EgIQAw%3D%3D",
		},
		{name: "playlist", args: playlistArgs(Home + "/playlist?list=PLx"), last: Home + "/playlist?list=PLx"},
		{name: "video", args: videoArgs(Home + "/watch?v=abcdefghijk"), last: Home + "/watch?v=abcdefghijk"},
		{name: "resolve", args: resolveArgs(Home+"/watch?v=abcdefghijk", "251"), last: Home + "/watch?v=abcdefghijk"},
		{name: "pipe", args: pipeArgs(Home+"/watch?v=abcdefghijk", audioFormat), last: Home + "/watch?v=abcdefghijk"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.GreaterOrEqual(t, len(tc.args), 2)
			assert.Equal(t, "--", tc.args[len(tc.args)-2])
			assert.Equal(t, tc.last, tc.args[len(tc.args)-1])
			assert.Equal(t, "--ignore-config", tc.args[0])

			for _, runtime := range []string{"deno", "node", "quickjs", "bun"} {
				assert.Contains(t, strings.Join(tc.args, " "), "--js-runtimes "+runtime)
			}
		})
	}
}

// TestResolveArgs covers the resolve and the pipe: the format they keep to, and that the
// resolve prints the media template and downloads nothing, while the pipe writes to stdout.
func TestResolveArgs(t *testing.T) {
	t.Parallel()

	resolve := resolveArgs(Home+"/watch?v=abcdefghijk", "140")
	assert.Equal(t, "140", resolve[slices.Index(resolve, "--format")+1])
	assert.Equal(t, mediaTemplate, resolve[slices.Index(resolve, "--print")+1])
	assert.Contains(t, resolve, "--no-playlist")

	pipe := pipeArgs(Home+"/watch?v=abcdefghijk", "140")
	assert.Equal(t, "-", pipe[slices.Index(pipe, "--output")+1])
	assert.Equal(t, "140", pipe[slices.Index(pipe, "--format")+1])

	assert.Equal(t, []string{"--ignore-config", "--verbose", "--no-js-runtimes"}, probeArgs())
}
