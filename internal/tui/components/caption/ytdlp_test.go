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

	for want, tools := range map[string]toolchain.Toolchain{
		"":                  works,
		"not found":         {Ytdlp: toolchain.Tool{Err: toolchain.ErrNoYtdlp}},
		"failed":            {Ytdlp: works.Ytdlp, Runtimes: works.Runtimes, Failure: errors.New("exit status 1")},
		"no JS runtime":     {Ytdlp: works.Ytdlp},
		"out of date":       {Ytdlp: works.Ytdlp, Runtimes: works.Runtimes, Outdated: true},
		"bun 1.4.2 too new": {Ytdlp: works.Ytdlp, Runtimes: bun},
	} {
		assert.Equal(t, want, YtdlpTrouble(&tools))
	}
}
