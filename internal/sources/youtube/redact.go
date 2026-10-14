// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// unknownLink stands for a link that names no host.
const unknownLink = "(link)"

var (
	// link finds the links in a text, such as the signed media URLs yt-dlp may name in an error.
	link = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s"'<>]+`)
	// browserFolder finds the folders yt-dlp names when it cannot read a browser's cookies, such
	// as could not find firefox cookies database in '/home/me/.zen/abcd.Default', which gofi
	// never shows.
	browserFolder = regexp.MustCompile(`(?i)\b(cookies database|containers\.json) in .*`)
)

// scrub cuts every link in a text to its scheme and host, since a media URL carries its
// signature in its query and sometimes in its path, drops the browser folders yt-dlp names when
// it cannot read cookies, and drops control characters, such as the escapes of terminal colors.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the scrubbed text.
func scrub(text string) string {
	text = link.ReplaceAllStringFunc(text, hostOf)
	text = browserFolder.ReplaceAllString(text, "$1")

	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}

		return r
	}, text)
}

// hostOf returns a link's scheme and host.
//
// Parameters:
//   - raw: the link.
//
// Returns:
//   - string: such as https://rr1---sn-abc.googlevideo.com, or "(link)" when it names no host.
func hostOf(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return unknownLink
	}

	return parsed.Scheme + "://" + parsed.Host
}

// redact cuts the URL inside a [url.Error], which the HTTP client returns, to its host, so the
// error never carries a signed media URL. Other errors are left alone, since gofi's own errors
// name no URL.
//
// Parameters:
//   - err: the error, or nil.
//
// Returns:
//   - error: the redacted error, or nil.
func redact(err error) error {
	urlErr, ok := errors.AsType[*url.Error](err)
	if !ok {
		return err
	}

	return &url.Error{Op: urlErr.Op, URL: hostOf(urlErr.URL), Err: urlErr.Err}
}
