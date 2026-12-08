// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtubetest

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// ResolveOutput returns what yt-dlp prints for a resolve of the test video through the media
// template.
//
// Parameters:
//   - tb: the test.
//   - ext: the format's extension, such as webm.
//   - size: the file's size, or 0 when unknown.
//
// Returns:
//   - string: the output, whose URL is on a media host and has "sig={{n}}", where the fake puts
//     the run's number.
func ResolveOutput(tb testing.TB, ext string, size int) string {
	tb.Helper()

	return ResolveLine(tb, ResolvedFormat(ext, size))
}

// FreshOutput prints a resolve whose URL expires six hours after a time, and carries sig={{n}}.
//
// Parameters:
//   - tb: the test.
//   - size: the file's size.
//   - from: the time the URL's lifetime counts from.
//
// Returns:
//   - string: the output.
func FreshOutput(tb testing.TB, size int, from time.Time) string {
	tb.Helper()

	format := ResolvedFormat("webm", size)

	format["url"] = "https://rr1---sn-fake.googlevideo.com/videoplayback?expire=" +
		strconv.FormatInt(from.Add(youtubeURLLife).Unix(), 10) + "&sig={{n}}"

	return ResolveLine(tb, format)
}

// ResolvedFormat returns the format a resolve prints, for a test to change before it is printed
// in a resolve of the test video.
//
// Parameters:
//   - ext: the format's extension, such as webm.
//   - size: the file's size, or 0 when unknown.
//
// Returns:
//   - map[string]any: the format, whose URL is on a media host and has "sig={{n}}".
func ResolvedFormat(ext string, size int) map[string]any {
	format := map[string]any{
		"format_id": "251", "url": "https://rr1---sn-fake.googlevideo.com/videoplayback?expire=1&sig={{n}}",
		"ext": ext, "acodec": "opus", "vcodec": "none", "container": ext + "_dash", "protocol": "https",
		"duration": youtubeLength,
		"http_headers": map[string]string{
			"User-Agent": "Mozilla/5.0 (fake)", "Accept": "*/*", "Accept-Language": "en-us,en;q=0.5",
			"Sec-Fetch-Mode": "navigate",
		},
		"downloader_options": map[string]int{"http_chunk_size": youtubeChunk},
	}

	if size > 0 {
		format["filesize"] = size
	}

	return format
}

// ResolveLine prints a resolve of the test video with format, as the media template does.
//
// Parameters:
//   - tb: the test.
//   - format: the format.
//
// Returns:
//   - string: the output line.
func ResolveLine(tb testing.TB, format map[string]any) string {
	tb.Helper()

	video := map[string]any{
		"id": "dQw4w9WgXcQ", "title": "Never Gonna", "extractor": "youtube", "extractor_key": "Youtube",
		"webpage_url": "https://www.youtube.com/watch?v=dQw4w9WgXcQ", "is_live": false, "live_status": "not_live",
	}

	data, err := json.Marshal(map[string]any{"video": video, "format": format})
	require.NoError(tb, err)

	return string(data) + "\n"
}
