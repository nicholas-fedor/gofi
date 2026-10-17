// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestProbeStatus covers the status line of each thing the check of yt-dlp can find: yt-dlp and
// the runtime it uses, QuickJS without a version, a runtime too new, none or none supported, and
// yt-dlp missing or not running.
func TestProbeStatus(t *testing.T) {
	t.Parallel()

	found := ytdlp.Tool{Err: nil, Path: "/usr/bin/yt-dlp", Version: "2026.08.19"}
	old := ytdlp.Runtime{Name: "node", Path: "/usr/bin/node", Version: "20.1.0", Min: "22.0.0"}
	broken := ytdlp.Runtime{Err: errors.New("exit 1"), Name: "deno", Path: "/usr/bin/deno", Min: "2.3.0"}

	tests := []struct {
		name  string
		tools ytdlp.Toolchain
		want  form.Status
	}{
		{
			name: "deno", tools: designtest.BoardToolchain(),
			want: form.Status{Text: "yt-dlp 2026.08.19 · deno 2.9.7", Tone: form.ToneDone},
		},
		{
			name: "after one too old", tools: ytdlp.Toolchain{Ytdlp: found, Runtimes: []ytdlp.Runtime{
				broken, old, {Name: "quickjs", Path: "/usr/bin/qjs", Min: "2023.12.9"},
			}},
			want: form.Status{Text: "yt-dlp 2026.08.19 · quickjs", Tone: form.ToneDone},
		},
		{
			name: "too new", tools: ytdlp.Toolchain{Ytdlp: found, Runtimes: []ytdlp.Runtime{
				{Name: "bun", Path: "/usr/bin/bun", Version: "1.4.2", Min: "1.2.11", Max: "1.3.14"},
			}},
			want: form.Status{Text: "yt-dlp 2026.08.19 · bun 1.4.2 too new · see gofi doctor", Tone: form.ToneWarn},
		},
		{
			name: "none", tools: ytdlp.Toolchain{Ytdlp: found},
			want: form.Status{Text: "yt-dlp 2026.08.19 · no JS runtime · see gofi doctor", Tone: form.ToneWarn},
		},
		{
			name: "none supported", tools: ytdlp.Toolchain{Ytdlp: found, Runtimes: []ytdlp.Runtime{old}},
			want: form.Status{Text: "yt-dlp 2026.08.19 · no JS runtime · see gofi doctor", Tone: form.ToneWarn},
		},
		{
			name: "missing", tools: ytdlp.Toolchain{Ytdlp: ytdlp.Tool{Err: ytdlp.ErrNoYtdlp}},
			want: form.Status{Text: "yt-dlp not found · see gofi doctor", Tone: form.ToneFailed},
		},
		{
			name: "broken", tools: ytdlp.Toolchain{Ytdlp: ytdlp.Tool{Err: errors.New("exit 2"), Path: "/usr/bin/yt-dlp"}},
			want: form.Status{Text: "yt-dlp does not run · see gofi doctor", Tone: form.ToneFailed},
		},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, probeStatus(&tt.tools), tt.name)
	}
}

// TestYouTubeFailedStatus covers the status line of each failure the dialog names in its own
// words, and of any other as the flows name it.
func TestYouTubeFailedStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err  error
		want string
	}{
		{err: fmt.Errorf("add YouTube: %w", ytdlp.ErrNoYtdlp), want: "yt-dlp not found · see gofi doctor"},
		{err: browsers.ErrBadProfile, want: badProfileCopy},
		{err: fmt.Errorf("start the Google sign-in: %w", google.ErrInvalidClient), want: badClientCopy},
		{err: google.ErrDenied, want: deniedCopy},
		{err: google.ErrCodeExpired, want: status.CodeExpiredCopy},
		{err: google.ErrAPIDisabled, want: apiDisabledCopy},
		{err: google.ErrQuota, want: quotaCopy},
		{err: secrets.ErrUnavailable, want: "No secrets store to keep the credentials in"},
		{err: errors.New("dial tcp: no route"), want: "Dial tcp: no route"},
	}

	for _, tt := range tests {
		assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, failure(tt.err), "%v", tt.err)
	}

	for _, text := range []string{badProfileCopy, badClientCopy, deniedCopy, apiDisabledCopy, quotaCopy} {
		assert.LessOrEqual(t, len([]rune(text)), dialogWidth-dialog.Insets-style.BorderCells, "%q fits the line", text)
	}
}
