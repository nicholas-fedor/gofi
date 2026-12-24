// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// TestYtdlpTrouble covers the words for each trouble with yt-dlp, which has none while it works.
func TestYtdlpTrouble(t *testing.T) {
	t.Parallel()

	works := accounts.BoardToolchain()
	bun := []toolchain.Runtime{{Name: "bun", Path: "/usr/bin/bun", Version: "1.4.2", Min: "1.2.11", Max: "1.3.14"}}

	// tests are what a look at yt-dlp found with the words for it.
	for name, tt := range map[string]struct {
		want  string
		tools toolchain.Toolchain
	}{
		"works":   {tools: works, want: ""},
		"missing": {tools: toolchain.Toolchain{Ytdlp: toolchain.Tool{Err: toolchain.ErrNoYtdlp}}, want: "not found"},
		"last run failed": {
			tools: toolchain.Toolchain{Ytdlp: works.Ytdlp, Runtimes: works.Runtimes, Failure: errors.New("exit status 1")},
			want:  "failed",
		},
		"no runtime": {tools: toolchain.Toolchain{Ytdlp: works.Ytdlp}, want: "no JS runtime"},
		"outdated": {
			tools: toolchain.Toolchain{Ytdlp: works.Ytdlp, Runtimes: works.Runtimes, Outdated: true}, want: "out of date",
		},
		"runtime too new": {tools: toolchain.Toolchain{Ytdlp: works.Ytdlp, Runtimes: bun}, want: "bun 1.4.2 too new"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, YtdlpTrouble(&tt.tools))
		})
	}
}
