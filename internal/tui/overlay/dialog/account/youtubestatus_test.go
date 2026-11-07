// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// TestProbeStatus covers the status line of each thing the check of yt-dlp can find: yt-dlp and
// the runtime it uses, QuickJS without a version, a runtime too new, none or none supported, and
// yt-dlp missing or not running.
func TestProbeStatus(t *testing.T) {
	t.Parallel()

	found := youtubekind.Tool{Err: nil, Path: "/usr/bin/yt-dlp", Version: "2026.08.19"}
	old := youtubekind.Runtime{Name: "node", Path: "/usr/bin/node", Version: "20.1.0", Min: "22.0.0"}
	broken := youtubekind.Runtime{Err: errors.New("exit 1"), Name: "deno", Path: "/usr/bin/deno", Min: "2.3.0"}

	tests := []struct {
		name  string
		tools youtubekind.Toolchain
		want  form.Status
	}{
		{
			name: "deno", tools: accounts.BoardToolchain(),
			want: form.Status{Text: "yt-dlp 2026.08.19 · deno 2.9.7", Tone: form.ToneDone},
		},
		{
			name: "after one too old", tools: youtubekind.Toolchain{Ytdlp: found, Runtimes: []youtubekind.Runtime{
				broken, old, {Name: "quickjs", Path: "/usr/bin/qjs", Min: "2023.12.9"},
			}},
			want: form.Status{Text: "yt-dlp 2026.08.19 · quickjs", Tone: form.ToneDone},
		},
		{
			name: "too new", tools: youtubekind.Toolchain{Ytdlp: found, Runtimes: []youtubekind.Runtime{
				{Name: "bun", Path: "/usr/bin/bun", Version: "1.4.2", Min: "1.2.11", Max: "1.3.14"},
			}},
			want: form.Status{Text: "yt-dlp 2026.08.19 · bun 1.4.2 too new · see gofi doctor", Tone: form.ToneWarn},
		},
		{
			name: "none", tools: youtubekind.Toolchain{Ytdlp: found},
			want: form.Status{Text: "yt-dlp 2026.08.19 · no JS runtime · see gofi doctor", Tone: form.ToneWarn},
		},
		{
			name: "none supported", tools: youtubekind.Toolchain{Ytdlp: found, Runtimes: []youtubekind.Runtime{old}},
			want: form.Status{Text: "yt-dlp 2026.08.19 · no JS runtime · see gofi doctor", Tone: form.ToneWarn},
		},
		{
			name: "missing", tools: youtubekind.Toolchain{Ytdlp: youtubekind.Tool{Err: youtubekind.ErrNoYtdlp}},
			want: form.Status{Text: "yt-dlp not found · see gofi doctor", Tone: form.ToneFailed},
		},
		{
			name: "broken", tools: youtubekind.Toolchain{Ytdlp: youtubekind.Tool{Err: errors.New("exit 2"), Path: "/usr/bin/yt-dlp"}},
			want: form.Status{Text: "yt-dlp does not run · see gofi doctor", Tone: form.ToneFailed},
		},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, probeStatus(&tt.tools), tt.name)
	}
}
