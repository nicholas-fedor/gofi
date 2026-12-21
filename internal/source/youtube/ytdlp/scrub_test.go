// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestScrub covers cutting every link in a text to its host, signed queries and paths
// included, and dropping control characters.
func TestScrub(t *testing.T) {
	t.Parallel()

	text := "fetch https://rr1---sn-x.googlevideo.com/videoplayback?sig=SECRET and " +
		"https://manifest.googlevideo.com/api/manifest/hls/sig/SECRET/file.m3u8 failed\x1b[0m\n"

	assert.Equal(t, "fetch https://rr1---sn-x.googlevideo.com and https://manifest.googlevideo.com failed[0m",
		scrub(text))
}

// TestScrubBrowserFolders covers dropping the folders yt-dlp names when it cannot read a browser's
// cookies, which gofi never shows.
func TestScrubBrowserFolders(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "could not find firefox cookies database",
		scrub("could not find firefox cookies database in '/home/me/.zen/abcd.Default'"))
	assert.Equal(t, `could not find brave cookies database`,
		scrub(`could not find brave cookies database in "/home/me/.var/app/com.brave.Browser"`))
	assert.Equal(t, "could not read containers.json", scrub("could not read containers.json in '/home/me/.zen'"))
}
