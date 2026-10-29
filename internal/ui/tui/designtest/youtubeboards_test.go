// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
)

// TestBoardYouTubeTools covers the boards' yt-dlp, with Deno, and their browsers: Brave and Zen
// found first, then every other browser gofi reads cookies from, not found.
func TestBoardYouTubeTools(t *testing.T) {
	t.Parallel()

	tools := BoardToolchain()
	assert.Equal(t, BoardYtdlpVersion, tools.Ytdlp.Version)
	assert.Equal(t, "deno", tools.Runtimes[0].Name)

	found := BoardBrowsers()
	assert.Len(t, found, len(browsers.Names())+len(browsers.Forks()))
	assert.Equal(t, []string{"brave", "zen"}, []string{found[0].Browser, found[1].Browser})
	assert.True(t, found[1].Found)
	assert.False(t, found[2].Found)
	assert.Equal(t, "nick", nickChannel().Channel)
}
