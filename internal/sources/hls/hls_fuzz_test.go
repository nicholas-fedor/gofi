// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"net/url"
	"testing"
)

// FuzzParsePlaylist feeds arbitrary text to the playlist parser, as a radio station's server
// can send, and checks what it lets through: every address in a parsed playlist is http or
// https with a host, whatever scheme the text names, a media playlist has a positive target
// duration, and no segment has a negative length or a range before its resource.
//
// The seed corpus holds a master playlist with an audio rendition, a media playlist with an
// initialization section, byte ranges and a gap, and playlists that name file, data and
// relative addresses.
func FuzzParsePlaylist(f *testing.F) {
	for _, seed := range []string{
		"#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=64000,CODECS=\"mp4a.40.2\",AUDIO=\"a\"\nlow.m3u8\n" +
			"#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"a\",URI=\"audio.m3u8\",DEFAULT=YES\n",
		"#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXT-X-MAP:URI=\"init.mp4\",BYTERANGE=\"720@0\"\n" +
			"#EXTINF:6,Artist - Title\n#EXT-X-BYTERANGE:1000@720\nseg.m4s\n#EXT-X-GAP\n#EXTINF:6,\nseg2.m4s\n#EXT-X-ENDLIST\n",
		"#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXTINF:6,\nfile:///etc/passwd\n#EXTINF:6,\ndata:audio/aac;base64,AAAA\n",
		"#EXTM3U\n#EXT-X-TARGETDURATION:0\n#EXTINF:-1,\n../../a.aac\n",
		"#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\nhttp://[::1\n",
		"#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXT-X-KEY:METHOD=AES-128,URI=\"k\"\n#EXTINF:6,\na.ts\n",
	} {
		f.Add([]byte(seed))
	}

	base, err := url.Parse("https://radio.example/live/index.m3u8")
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, body []byte) {
		parsed, err := parsePlaylist(base, body)
		if err != nil {
			return
		}

		if parsed.master != nil {
			for _, v := range parsed.master.variants {
				checkAddress(t, v.uri)
			}

			for _, r := range parsed.master.audio {
				if r.uri != nil {
					checkAddress(t, r.uri)
				}
			}
		}

		if parsed.media != nil {
			checkMedia(t, parsed.media)
		}
	})
}

// checkMedia fails the test for a media playlist the parser should not let through.
//
// Parameters:
//   - t: the test.
//   - parsed: the playlist.
func checkMedia(t *testing.T, parsed *media) {
	t.Helper()

	if parsed.target <= 0 {
		t.Fatalf("target duration %v", parsed.target)
	}

	segments := parsed.segments
	if parsed.init != nil {
		segments = append(segments, *parsed.init)
	}

	for _, seg := range segments {
		checkAddress(t, seg.uri)

		if seg.duration < 0 || seg.offset < -1 || seg.length < 0 {
			t.Fatalf("segment of %v at %d for %d", seg.duration, seg.offset, seg.length)
		}
	}
}

// checkAddress fails the test for an address that is not http or https with a host.
//
// Parameters:
//   - t: the test.
//   - uri: the address.
func checkAddress(t *testing.T, uri *url.URL) {
	t.Helper()

	if uri == nil || (uri.Scheme != "http" && uri.Scheme != "https") || uri.Host == "" {
		t.Fatalf("let through the address %v", uri)
	}
}
