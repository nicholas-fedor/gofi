// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDownloadInfo covers the info a download from the resolve reads. It holds the video's
// details with the format as its only one. The format's headers are the ones gofi requests the
// media with, and no cookies are anywhere.
func TestDownloadInfo(t *testing.T) {
	t.Parallel()

	found := resolved{
		Video: json.RawMessage(`{"id":"dQw4w9WgXcQ","webpage_url":"https://www.youtube.com/watch?v=dQw4w9WgXcQ",` +
			`"is_live":true,"cookies":"SID=x"}`),
		Format: json.RawMessage(`{"format_id":"234","url":"https://manifest.googlevideo.com/hls",` +
			`"protocol":"m3u8_native","http_headers":{"Cookie":"SID=x","User-Agent":"yt"},"cookies":"SID=x"}`),
	}

	info := downloadInfo(&found, http.Header{"User-Agent": {"yt"}})
	require.NotNil(t, info)
	assert.NotContains(t, string(info), "SID=x")

	var decoded map[string]any

	require.NoError(t, json.Unmarshal(info, &decoded))
	assert.Equal(t, "dQw4w9WgXcQ", decoded["id"])
	assert.Equal(t, true, decoded["is_live"])

	formats, ok := decoded["formats"].([]any)
	require.True(t, ok)
	require.Len(t, formats, 1)

	format, ok := formats[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "234", format["format_id"])
	assert.Equal(t, "m3u8_native", format["protocol"])
	assert.Equal(t, map[string]any{"User-Agent": "yt"}, format["http_headers"])
}

// TestDownloadInfoNone covers a resolve that printed too little for a download from it: no video,
// a video without an ID, no format, and output that is not an object.
func TestDownloadInfoNone(t *testing.T) {
	t.Parallel()

	format := json.RawMessage(`{"format_id":"251"}`)

	for name, found := range map[string]resolved{
		"no video":       {Video: nil, Format: format},
		"no id":          {Video: json.RawMessage(`{"title":"x"}`), Format: format},
		"no format":      {Video: json.RawMessage(`{"id":"dQw4w9WgXcQ"}`), Format: json.RawMessage(`{}`)},
		"not an object":  {Video: json.RawMessage(`"x"`), Format: format},
		"format is null": {Video: json.RawMessage(`{"id":"dQw4w9WgXcQ"}`), Format: json.RawMessage(`null`)},
	} {
		assert.Nil(t, downloadInfo(&found, http.Header{}), name)
	}
}
