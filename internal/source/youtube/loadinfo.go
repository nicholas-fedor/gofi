// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"encoding/json"
	"net/http"
)

// The keys of yt-dlp's info dictionary that a download from it reads or gofi leaves out.
const (
	// infoID is the key of the video's ID, without which yt-dlp refuses the info.
	infoID = "id"
	// infoFormats is the key of the formats yt-dlp picks the download's from.
	infoFormats = "formats"
	// infoHeaders is the key of a format's request headers.
	infoHeaders = "http_headers"
	// infoCookies is the key yt-dlp keeps a format's cookies under, which gofi never passes on.
	infoCookies = "cookies" //nolint:goconst // yt-dlp's key shares its word with a sign-in method by chance.
)

// downloadInfo builds the info dictionary yt-dlp's --load-info-json reads for a download that
// skips extracting the video again: the video's own details, with the chosen format as its only
// one. The format's headers are the ones gofi requests the media with, so no Cookie header and
// no cookies pass back to yt-dlp, which reads the browser's cookies itself.
//
// Parameters:
//   - found: what the resolve printed.
//   - header: the format's request headers, without cookies.
//
// Returns:
//   - []byte: the info as JSON, or nil when the resolve printed no video ID or no format.
func downloadInfo(found *resolved, header http.Header) []byte {
	var video, chosen map[string]json.RawMessage

	if json.Unmarshal(found.Video, &video) != nil || json.Unmarshal(found.Format, &chosen) != nil {
		return nil
	}

	if len(video[infoID]) == 0 || len(chosen) == 0 {
		return nil
	}

	headers := make(map[string]string, len(header))
	for name := range header {
		headers[name] = header.Get(name)
	}

	// A map of strings always encodes.
	encoded, _ := json.Marshal(headers)

	delete(video, infoCookies)
	delete(chosen, infoCookies)

	chosen[infoHeaders] = encoded

	formats, err := json.Marshal([]map[string]json.RawMessage{chosen})
	if err != nil {
		return nil
	}

	video[infoFormats] = formats

	info, err := json.Marshal(video)
	if err != nil {
		return nil
	}

	return info
}
