// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"net/url"
	"testing"
)

// FuzzParsePlaylist feeds arbitrary text to the playlist parser, as a radio station's server
// can send. It checks what the parser lets through:
//   - every address in a parsed playlist is http or https with a host, whatever scheme the text
//     names.
//   - a media playlist has a positive target duration.
//   - no segment has a negative length or a range before its resource.
//
// The seed corpus holds:
//   - a master playlist with an audio rendition.
//   - a media playlist with an initialization section, byte ranges and a gap.
//   - playlists that name file, data and relative addresses.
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
func checkMedia(t *testing.T, parsed *mediaPlaylist) {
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

// FuzzID3Title feeds arbitrary bytes to the ID3 reader, as the segments of a station's stream
// can start with. It checks that the reader measures a tag within the most a syncsafe size can
// say. It checks that the reader reads a title without panicking, however the frames and their
// encodings lie.
//
// The seed corpus holds ID3v2.3 and ID3v2.4 tags with Latin-1, UTF-16 and UTF-8 title frames,
// an extended header and a footer.
func FuzzID3Title(f *testing.F) {
	frame := func(id string, body []byte) []byte {
		return append(append([]byte(id), 0, 0, 0, byte(len(body)), 0, 0), body...)
	}

	tag := func(version, flags byte, frames ...[]byte) []byte {
		var body []byte
		for _, fr := range frames {
			body = append(body, fr...)
		}

		return append([]byte{'I', 'D', '3', version, 0, flags, 0, 0, byte(len(body) >> 7), byte(len(body) & 0x7f)}, body...)
	}

	f.Add(tag(3, 0, frame("TIT2", []byte("\x00Teardrop")), frame("TPE1", []byte("\x00Massive Attack"))))
	f.Add(tag(4, 0, frame("TIT2", []byte("\x01\xff\xfeT\x00e\x00"))))
	f.Add(tag(4, 0x10, frame("TIT2", []byte("\x03Jóga"))))
	f.Add(tag(4, 0x40, []byte{0, 0, 0, 6, 1, 0}, frame("TIT2", []byte("\x00x"))))

	f.Fuzz(func(t *testing.T, data []byte) {
		if size := id3Size(data); size < 0 || size > 2*id3HeaderSize+(1<<28) {
			t.Fatalf("measured a tag of %d bytes", size)
		}

		_ = id3Title(data)
	})
}
