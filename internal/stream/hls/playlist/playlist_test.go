// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParsePlaylist covers telling the two kinds of playlist apart.
//
// It covers refusing text that is no HLS playlist, which is a plain M3U list of stream addresses, a
// file without the header, or a header with nothing after it. A byte order mark and CRLF line ends
// are allowed.
func TestParsePlaylist(t *testing.T) {
	t.Parallel()

	base, err := url.Parse("http://radio.example/live/index.m3u8")
	require.NoError(t, err)

	tests := []struct {
		// name names the case.
		name string
		// body is the playlist text.
		body string
		// master and media report which kind the playlist is.
		master, media bool
		// err is the error expected.
		err error
	}{
		{name: "master", body: "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\na.m3u8\n", master: true, media: false, err: nil},
		{
			name: "media with a byte order mark and CRLF", body: "\uFEFF#EXTM3U\r\n#EXT-X-TARGETDURATION:6\r\n",
			master: false, media: true, err: nil,
		},
		{name: "plain m3u", body: "#EXTM3U\n#EXTINF:-1,Groove Salad\nhttp://radio.example/stream.mp3\n", err: ErrNotHLS},
		{name: "plain list without header", body: "http://radio.example/stream.mp3\n", err: ErrNotHLS},
		{name: "header alone", body: "#EXTM3U\n", err: ErrNotHLS},
		{name: "empty", body: "", err: ErrNotHLS},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			parsed, err := Parse(base, []byte(tt.body))
			if tt.err != nil {
				require.ErrorIs(t, err, tt.err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.master, parsed.Master != nil)
			assert.Equal(t, tt.media, parsed.Media != nil)
		})
	}
}

// TestResolve covers resolving a playlist's URIs against its address. A relative path, a path from
// the root, and an absolute address resolve. An address of another scheme and one that does not
// parse are refused.
func TestResolve(t *testing.T) {
	t.Parallel()

	base, err := url.Parse("https://cdn.example/live/radio/index.m3u8?token=abc")
	require.NoError(t, err)

	tests := []struct {
		// ref is the URI in the playlist.
		ref string
		// want is the address it resolves to, or "" for a refusal.
		want string
	}{
		{ref: "seg1.aac", want: "https://cdn.example/live/radio/seg1.aac"},
		{ref: "/other/seg1.aac", want: "https://cdn.example/other/seg1.aac"},
		{ref: "http://edge.example/seg1.aac", want: "http://edge.example/seg1.aac"},
		{ref: "ftp://edge.example/seg1.aac", want: ""},
		{ref: "http://[::1", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.ref, func(t *testing.T) {
			t.Parallel()

			got, err := resolve(base, tt.ref)
			if tt.want == "" {
				require.ErrorIs(t, err, ErrBadPlaylist)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got.String())
		})
	}
}
