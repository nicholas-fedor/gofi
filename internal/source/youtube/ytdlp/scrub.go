// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/nicholas-fedor/gofi/internal/httpx"
)

var (
	// link finds the links in a text, such as the signed media URLs yt-dlp may name in an error.
	link = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s"'<>]+`)
	// browserFolder finds the folders yt-dlp names when it cannot read a browser's cookies, such as
	// "could not find firefox cookies database in '/home/me/.zen/abcd.Default'", which gofi never
	// shows.
	browserFolder = regexp.MustCompile(`(?i)\b(cookies database|containers\.json) in .*`)
)

// scrub cuts every link in a text to its scheme and host, since a media URL has its signature in its
// query and sometimes in its path.
//
// It drops the folders of browsers that yt-dlp mentions when it cannot read cookies. It also drops
// control characters, such as the escapes of terminal colors.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the scrubbed text.
func scrub(text string) string {
	text = link.ReplaceAllStringFunc(text, httpx.HostOf)
	text = browserFolder.ReplaceAllString(text, "$1")

	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}

		return r
	}, text)
}
