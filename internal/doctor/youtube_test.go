// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// jsRuntime returns a runtime found on the PATH with the limits yt-dlp's guide gives it.
//
// Parameters:
//   - name: deno, node, quickjs or bun.
//   - version: its version, or "".
//
// Returns:
//   - youtube.Runtime: the runtime.
func jsRuntime(name, version string) youtube.Runtime {
	limits := map[string][2]string{
		"deno": {"2.3.0", ""}, "node": {"22.0.0", ""}, "quickjs": {"2023.12.9", ""}, "bun": {"1.2.11", "1.3.14"},
	}[name]

	return youtube.Runtime{Err: nil, Name: name, Path: "/usr/bin/" + name, Version: version, Min: limits[0], Max: limits[1]}
}

// TestCheckYouTube covers the YouTube checks: yt-dlp with its version and yt-dlp-ejs, and the
// runtime yt-dlp uses with the others found, where every shortfall is a warning and the report
// never fails for it.
func TestCheckYouTube(t *testing.T) {
	t.Parallel()

	ytdlp := youtube.Tool{Err: nil, Path: "/usr/bin/yt-dlp", Version: "2026.08.19"}

	// cases lists what was found with the checks it gives.
	cases := []struct {
		name  string
		tools youtube.Toolchain
		want  []Check
	}{
		{
			name: "all there",
			tools: youtube.Toolchain{
				Ytdlp: ytdlp, EJS: "0.8.0", Runtimes: []youtube.Runtime{jsRuntime("deno", "2.9.7"), jsRuntime("bun", "1.4.2")},
			},
			want: []Check{
				{Name: "yt-dlp", Detail: "/usr/bin/yt-dlp 2026.08.19"},
				{Name: "yt-dlp-ejs", Detail: "0.8.0"},
				{Name: "js runtime", Detail: "deno 2.9.7, also bun 1.4.2 (newer than 1.3.14)"},
			},
		},
		{
			name: "old node before quickjs",
			tools: youtube.Toolchain{
				Ytdlp: ytdlp, EJS: "0.8.0", Runtimes: []youtube.Runtime{jsRuntime("node", "20.1.0"), jsRuntime("quickjs", "")},
			},
			want: []Check{
				{Name: "yt-dlp", Detail: "/usr/bin/yt-dlp 2026.08.19"},
				{Name: "yt-dlp-ejs", Detail: "0.8.0"},
				{Name: "js runtime", Detail: "quickjs, also node 20.1.0 (older than 22.0.0)"},
			},
		},
		{
			name:  "bun too new",
			tools: youtube.Toolchain{Ytdlp: ytdlp, EJS: "", Runtimes: []youtube.Runtime{jsRuntime("bun", "1.4.2")}},
			want: []Check{
				{Name: "yt-dlp", Detail: "/usr/bin/yt-dlp 2026.08.19"},
				{Name: "yt-dlp-ejs", Warn: noEJSWarn},
				{
					Name: "js runtime", Detail: "bun 1.4.2 (newer than 1.3.14)",
					Warn: "bun 1.4.2 is newer than 1.3.14, the newest bun yt-dlp supports",
				},
			},
		},
		{
			name: "nothing",
			tools: youtube.Toolchain{
				Ytdlp: youtube.Tool{Err: youtube.ErrNoYtdlp, Path: "", Version: ""}, EJS: "", Runtimes: nil,
			},
			want: []Check{{Name: "yt-dlp", Warn: noYtdlpWarn}, {Name: "js runtime", Warn: noRuntimeWarn}},
		},
		{
			name: "none supported",
			tools: youtube.Toolchain{
				Ytdlp: youtube.Tool{Err: errors.New("exit status 1"), Path: "/usr/bin/yt-dlp", Version: ""}, EJS: "",
				Runtimes: []youtube.Runtime{jsRuntime("node", "18.0.0")},
			},
			want: []Check{
				{Name: "yt-dlp", Warn: "/usr/bin/yt-dlp does not run: exit status 1"},
				{Name: "yt-dlp-ejs", Warn: noEJSWarn},
				{Name: "js runtime", Warn: "yt-dlp supports none of node 18.0.0 (older than 22.0.0)"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			checks := CheckYouTube(&tc.tools)
			assert.Equal(t, tc.want, checks)

			var out bytes.Buffer

			require.NoError(t, Report(&out, checks), "a missing tool never fails the report")
		})
	}
}

// TestRuntimeUnknownVersion covers a runtime whose version could not be read, which yt-dlp is
// not counted on to use.
func TestRuntimeUnknownVersion(t *testing.T) {
	t.Parallel()

	broken := jsRuntime("deno", "")
	broken.Err = errors.New("printed no version")

	check := runtimeCheck([]youtube.Runtime{broken, jsRuntime("node", "22.1.0")})
	assert.Equal(t, "node 22.1.0, also deno (version unknown)", check.Detail)
	assert.Empty(t, check.Warn)
}
