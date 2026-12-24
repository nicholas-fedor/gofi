// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestDrawStatus covers each tone's mark and color, the text cut to the width, and a blank
// status drawing nothing.
func TestDrawStatus(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	// tests lists each status with the line it draws and its mark's color.
	tests := []struct {
		name   string
		status Status
		want   string
		tone   theme.Token
	}{
		{name: "busy", status: Status{Text: "Connecting…", Tone: ToneBusy}, want: "◐ Connecting…", tone: theme.Accent},
		{name: "done", status: Status{Text: "Connected", Tone: ToneDone}, want: "✓ Connected", tone: theme.Success},
		{
			name: "failed", status: Status{Text: "Dial tcp: no route to the server", Tone: ToneFailed},
			want: "× Dial tcp: no…", tone: theme.Error,
		},
		{name: "warn", status: Status{Text: "no JS runtime", Tone: ToneWarn}, want: "▲ no JS runtime", tone: theme.Warning},
		{name: "note", status: Status{Text: "yt-dlp not found", Tone: ToneNote}, want: "yt-dlp not fou…", tone: theme.TextDim},
		{name: "blank", status: Status{Text: "", Tone: ToneNone}, want: "", tone: theme.Text},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(16, 1, pal.Base)
			DrawStatus(cv, 0, 0, 15, &tt.status, pal)

			assert.Equal(t, tt.want, strings.TrimRight(cv.Plain(), " "))

			if tt.status.Tone != ToneNone {
				assert.Equal(t, pal.Style(tt.tone, theme.Surface, false), cv.StyleAt(0, 0))
			}
		})
	}
}
