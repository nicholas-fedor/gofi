// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// TestYtdlpStatus covers the status line of each thing the check of yt-dlp can find:
//   - yt-dlp and the runtime it uses.
//   - QuickJS without a version.
//   - a runtime too new, and none or none supported.
//   - a yt-dlp that does not run.
//   - yt-dlp missing, which is a note.
//   - yt-dlp missing with the Browser cookies row checked, which is a warning in the words of the
//     dialog's kind.
func TestYtdlpStatus(t *testing.T) {
	t.Parallel()

	found := toolchain.Tool{Err: nil, Path: "/usr/bin/yt-dlp", Version: "2026.08.19"}
	old := toolchain.Runtime{Name: "node", Path: "/usr/bin/node", Version: "20.1.0", Min: "22.0.0"}
	broken := toolchain.Runtime{Err: errors.New("exit 1"), Name: "deno", Path: "/usr/bin/deno", Min: "2.3.0"}

	tests := []struct {
		name    string
		tools   toolchain.Toolchain
		want    form.Status
		cookies bool
	}{
		{
			name: "deno", tools: accounts.BoardToolchain(),
			want: form.Status{Text: "yt-dlp 2026.08.19 · deno 2.9.7", Tone: form.ToneDone},
		},
		{
			name: "after one too old", tools: toolchain.Toolchain{Ytdlp: found, Runtimes: []toolchain.Runtime{
				broken, old, {Name: "quickjs", Path: "/usr/bin/qjs", Min: "2023.12.9"},
			}},
			want: form.Status{Text: "yt-dlp 2026.08.19 · quickjs", Tone: form.ToneDone},
		},
		{
			name: "too new", tools: toolchain.Toolchain{Ytdlp: found, Runtimes: []toolchain.Runtime{
				{Name: "bun", Path: "/usr/bin/bun", Version: "1.4.2", Min: "1.2.11", Max: "1.3.14"},
			}},
			want: form.Status{Text: "yt-dlp 2026.08.19 · bun 1.4.2 too new · see gofi doctor", Tone: form.ToneWarn},
		},
		{
			name: "none", tools: toolchain.Toolchain{Ytdlp: found},
			want: form.Status{Text: "yt-dlp 2026.08.19 · no JS runtime · see gofi doctor", Tone: form.ToneWarn},
		},
		{
			name: "none supported", tools: toolchain.Toolchain{Ytdlp: found, Runtimes: []toolchain.Runtime{old}},
			want: form.Status{Text: "yt-dlp 2026.08.19 · no JS runtime · see gofi doctor", Tone: form.ToneWarn},
		},
		{
			name: "missing", tools: toolchain.Toolchain{Ytdlp: toolchain.Tool{Err: toolchain.ErrNoYtdlp}},
			want: form.Status{Text: "yt-dlp not found · live streams and cookies need it", Tone: form.ToneNote},
		},
		{
			name: "missing with cookies", tools: toolchain.Toolchain{Ytdlp: toolchain.Tool{Err: toolchain.ErrNoYtdlp}},
			cookies: true, want: form.Status{Text: word(toolchain.ErrNoYtdlp).Text, Tone: form.ToneWarn},
		},
		{
			name: "broken", tools: toolchain.Toolchain{Ytdlp: toolchain.Tool{Err: errors.New("exit 2"), Path: "/usr/bin/yt-dlp"}},
			want: form.Status{Text: "yt-dlp does not run · see gofi doctor", Tone: form.ToneWarn},
		},
	}

	for _, tt := range tests {
		f := ytAdd(t, newFakeYouTube(t), accounts.Ways{Cookies: tt.cookies})
		f.tools = &tt.tools

		assert.Equal(t, tt.want, f.ytdlpStatus(), tt.name)
	}
}
