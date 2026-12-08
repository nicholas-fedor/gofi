// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// maxFuzzOutput is the largest yt-dlp output the fuzz target reads. It is larger than every seed
// and small enough for a fast run.
const maxFuzzOutput = 1 << 16

// FuzzResolveOutput feeds arbitrary bytes to the reading of a resolve's output, as the media
// template prints it. It builds the info a download loads from it, as a resolve does. It
// checks that the info is nil or one JSON object that holds the format as its only one, with no
// cookies in the video, in the format or in its headers.
//
// The seed corpus holds resolves of the test video with a plain format and with one whose
// headers and fields include cookies, a resolve with no video ID, and output with lines before
// the JSON.
func FuzzResolveOutput(f *testing.F) {
	video := `{"id":"dQw4w9WgXcQ","title":"Never Gonna","extractor":"youtube","live_status":"not_live",` +
		`"cookies":"SID=1"}`

	for _, seed := range []string{
		`{"video":` + video + `,"format":{"format_id":"251","url":"https://rr1---sn-abc.googlevideo.com/videoplayback",` +
			`"ext":"webm","protocol":"https","filesize":3500000,"duration":212.1,` +
			`"downloader_options":{"http_chunk_size":10485760},"http_headers":{"User-Agent":"Mozilla/5.0"}}}`,
		"[info] 251\n" + `{"video":` + video + `,"format":{"format_id":"140","cookies":"SID=1",` +
			`"http_headers":{"cookie":"SID=1","COOKIE":"SID=2","Accept":"*/*"}}}`,
		`{"video":{"title":"no id"},"format":{"format_id":"251"}}`,
		`{"video":{"id":"x"},"format":{}}`,
		`{"video":null,"format":null}`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, out []byte) {
		if len(out) > maxFuzzOutput {
			return
		}

		var (
			found  resolved
			chosen format
		)

		if json.Unmarshal(ytdlp.LastLine(out), &found) != nil || json.Unmarshal(found.Format, &chosen) != nil {
			return
		}

		header := make(http.Header, len(chosen.Headers))
		for name, value := range chosen.Headers {
			header.Set(name, value)
		}

		header.Del("Cookie")

		checkInfo(t, downloadInfo(&found, header))
	})
}

// checkInfo fails the test for download info that is not one JSON object holding a video ID and
// the format as its only one, or that has cookies in the video, the format or its headers.
//
// Parameters:
//   - t: the test.
//   - info: the info, or nil.
func checkInfo(t *testing.T, info []byte) {
	t.Helper()

	if info == nil {
		return
	}

	var video map[string]json.RawMessage

	if json.Unmarshal(info, &video) != nil || len(video[infoID]) == 0 {
		t.Fatalf("built the info %s", info)
	}

	var formats []map[string]json.RawMessage

	if json.Unmarshal(video[infoFormats], &formats) != nil || len(formats) != 1 {
		t.Fatalf("built the formats %s", video[infoFormats])
	}

	var headers map[string]string

	if json.Unmarshal(formats[0][infoHeaders], &headers) != nil {
		t.Fatalf("built the headers %s", formats[0][infoHeaders])
	}

	_, videoCookies := video[infoCookies]
	_, formatCookies := formats[0][infoCookies]

	if videoCookies || formatCookies {
		t.Fatalf("passed cookies on in %s", info)
	}

	for name := range headers {
		if http.CanonicalHeaderKey(name) == "Cookie" {
			t.Fatalf("passed the header %q on", name)
		}
	}
}
