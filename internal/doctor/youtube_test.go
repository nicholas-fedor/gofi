// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// jsRuntime returns a runtime found on the PATH with the limits yt-dlp's guide gives it.
//
// Parameters:
//   - name: deno, node, quickjs, or bun.
//   - version: its version, or "".
//
// Returns:
//   - toolchain.Runtime: the runtime.
func jsRuntime(name, version string) toolchain.Runtime {
	limits := map[string][2]string{
		"deno": {"2.3.0", ""}, "node": {"22.0.0", ""}, "quickjs": {"2023.12.9", ""}, "bun": {"1.2.11", "1.3.14"},
	}[name]

	return toolchain.Runtime{Err: nil, Name: name, Path: "/usr/bin/" + name, Version: version, Min: limits[0], Max: limits[1]}
}

// foundTools is a yt-dlp lookup that answers from memory.
type foundTools struct {
	// ejs is the version EJS returns.
	ejs string
	// tools is what Probe finds.
	tools toolchain.Toolchain
}

// EJS returns the version the test gives.
//
// Returns:
//   - string: the version.
func (f foundTools) EJS(context.Context) string {
	return f.ejs
}

// Probe returns the toolchain the test gives.
//
// Returns:
//   - toolchain.Toolchain: the toolchain.
func (f foundTools) Probe(context.Context) toolchain.Toolchain {
	return f.tools
}

// noYtdlpHere returns the YouTube checks of a computer without yt-dlp and with no sources.
//
// Returns:
//   - YouTube: the checks.
func noYtdlpHere() YouTube {
	return YouTube{
		Ytdlp:    foundTools{ejs: "", tools: toolchain.Toolchain{Ytdlp: toolchain.Tool{Err: toolchain.ErrNoYtdlp}}},
		Accounts: func(context.Context) ([]accounts.Account, error) { return nil, nil },
	}
}

// TestYouTubeChecks covers the checks of yt-dlp with its version, of yt-dlp-ejs, and of the runtime
// yt-dlp uses with the others found. Each shortfall is a warning that does not fail the report.
func TestYouTubeChecks(t *testing.T) {
	t.Parallel()

	found := toolchain.Tool{Err: nil, Path: "/usr/bin/yt-dlp", Version: "2026.08.19"}
	deno := []toolchain.Runtime{jsRuntime("deno", "2.9.7")}

	works := Check{Name: "yt-dlp", Detail: "/usr/bin/yt-dlp 2026.08.19"}
	ejs, runs := Check{Name: "yt-dlp-ejs", Detail: "0.8.0"}, Check{Name: "js runtime", Detail: "deno 2.9.7"}

	// cases lists what was found with the checks it gives.
	cases := []struct {
		name  string
		ejs   string
		tools toolchain.Toolchain
		want  []Check
	}{
		{
			name: "all there", ejs: "0.8.0",
			tools: toolchain.Toolchain{
				Ytdlp: found, Runtimes: []toolchain.Runtime{jsRuntime("deno", "2.9.7"), jsRuntime("bun", "1.4.2")},
			},
			want: []Check{
				works, ejs, {Name: "js runtime", Detail: "deno 2.9.7, also bun 1.4.2 (newer than 1.3.14)"},
			},
		},
		{
			name: "old node before quickjs", ejs: "0.8.0",
			tools: toolchain.Toolchain{
				Ytdlp: found, Runtimes: []toolchain.Runtime{jsRuntime("node", "20.1.0"), jsRuntime("quickjs", "")},
			},
			want: []Check{
				works, ejs, {Name: "js runtime", Detail: "quickjs, also node 20.1.0 (older than 22.0.0)"},
			},
		},
		{
			name:  "bun too new",
			tools: toolchain.Toolchain{Ytdlp: found, Runtimes: []toolchain.Runtime{jsRuntime("bun", "1.4.2")}},
			want: []Check{
				works,
				{Name: "yt-dlp-ejs", Warn: noEJSWarn},
				{
					Name: "js runtime", Detail: "bun 1.4.2 (newer than 1.3.14)",
					Warn: "bun 1.4.2 is newer than 1.3.14, the newest bun yt-dlp supports",
				},
			},
		},
		{
			name: "no runtime", ejs: "0.8.0", tools: toolchain.Toolchain{Ytdlp: found},
			want: []Check{works, ejs, {Name: "js runtime", Warn: noRuntimeWarn}},
		},
		{
			name: "none supported",
			tools: toolchain.Toolchain{
				Ytdlp:    toolchain.Tool{Err: errors.New("exit status 1"), Path: "/usr/bin/yt-dlp", Version: ""},
				Runtimes: []toolchain.Runtime{jsRuntime("node", "18.0.0")},
			},
			want: []Check{
				{Name: "yt-dlp", Detail: "/usr/bin/yt-dlp", Warn: "/usr/bin/yt-dlp does not run: exit status 1"},
				{Name: "yt-dlp-ejs", Warn: noEJSWarn},
				{Name: "js runtime", Warn: "yt-dlp supports none of node 18.0.0 (older than 22.0.0)"},
			},
		},
		{
			name: "out of date", ejs: "0.8.0", tools: toolchain.Toolchain{Ytdlp: found, Runtimes: deno, Outdated: true},
			want: []Check{
				{
					Name: "yt-dlp", Detail: works.Detail,
					Warn: "/usr/bin/yt-dlp 2026.08.19 is more than 90 days old, so update it",
				}, ejs, runs,
			},
		},
		{
			name: "failed", ejs: "0.8.0",
			tools: toolchain.Toolchain{Ytdlp: found, Runtimes: deno, Outdated: true, Failure: errors.New("exit status 1")},
			want: []Check{
				{
					Name: "yt-dlp", Detail: works.Detail,
					Warn: "/usr/bin/yt-dlp 2026.08.19 failed on its last run, so update it: exit status 1",
				}, ejs, runs,
			},
		},
		{
			name:  "not installed",
			tools: toolchain.Toolchain{Ytdlp: toolchain.Tool{Err: toolchain.ErrNoYtdlp}, Runtimes: deno},
			want:  []Check{{Name: "yt-dlp", Detail: noYtdlp}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			checks := YouTube{
				Ytdlp: foundTools{ejs: tc.ejs, tools: tc.tools}, Accounts: noYtdlpHere().Accounts,
			}.Checks(t.Context())
			assert.Equal(t, tc.want, checks)

			var out bytes.Buffer

			require.NoError(t, report(&out, checks), "a missing tool never fails the report")
		})
	}
}

// TestMissingYtdlp covers a computer without yt-dlp by the sources the user has. Only a source that
// reads browser cookies makes it a warning. Sources that cannot be listed make it one too, with the
// reason.
func TestMissingYtdlp(t *testing.T) {
	t.Parallel()

	cookies := youtubelogin.Login{Cookies: &browsers.Cookies{Browser: "firefox", Profile: ""}, Google: false}

	cases := []struct {
		name string
		all  []accounts.Account
		err  error
		want Check
	}{
		{name: "no sources", want: Check{Name: "yt-dlp", Detail: "not installed, optional"}},
		{
			name: "no cookies",
			all:  []accounts.Account{{Kind: accounts.KindYouTube}, {Kind: accounts.KindPlex, Extra: cookies.Extra()}},
			want: Check{Name: "yt-dlp", Detail: "not installed, optional"},
		},
		{
			name: "cookies",
			all:  []accounts.Account{{Kind: accounts.KindYouTube}, {Kind: accounts.KindYouTube, Extra: cookies.Extra()}},
			want: Check{Name: "yt-dlp", Detail: noYtdlp, Warn: "not installed, which browser cookies need"},
		},
		{
			name: "sources not read", err: errNoDatabase,
			want: Check{
				Name: "yt-dlp", Detail: noYtdlp,
				Warn: "not installed, and the sources were not read: database is locked",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			checks := YouTube{
				Ytdlp:    noYtdlpHere().Ytdlp,
				Accounts: func(context.Context) ([]accounts.Account, error) { return tc.all, tc.err },
			}.Checks(t.Context())
			assert.Equal(t, []Check{tc.want}, checks)
		})
	}
}

// TestRuntimeUnknownVersion covers a runtime whose version could not be read, which yt-dlp is not
// counted on to use.
func TestRuntimeUnknownVersion(t *testing.T) {
	t.Parallel()

	broken := jsRuntime("deno", "")
	broken.Err = errors.New("printed no version")

	check := runtimeCheck(&toolchain.Toolchain{Runtimes: []toolchain.Runtime{broken, jsRuntime("node", "22.1.0")}})
	assert.Equal(t, "node 22.1.0, also deno (version unknown)", check.Detail)
	assert.Empty(t, check.Warn)
}
