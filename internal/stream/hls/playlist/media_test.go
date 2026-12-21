// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mediaBase is the address the media playlists of the tests come from.
const mediaBase = "http://radio.example/live/index.m3u8"

// parseMediaText parses the text of a media playlist from http://radio.example/live/index.m3u8.
//
// Parameters:
//   - t: the test.
//   - body: the playlist text, header included.
//
// Returns:
//   - *[Media]: the playlist.
//   - error: the parse failure.
func parseMediaText(t *testing.T, body string) (*Media, error) {
	t.Helper()

	base, err := url.Parse(mediaBase)
	require.NoError(t, err)

	parsed, err := Parse(base, []byte(body))
	if err != nil {
		return nil, err
	}

	require.NotNil(t, parsed.Media)

	return parsed.Media, nil
}

// TestParseMediaLive covers a live playlist:
//   - the target duration.
//   - the media sequence numbering the segments.
//   - each segment's duration, title, and address.
//   - no end.
func TestParseMediaLive(t *testing.T) {
	t.Parallel()

	parsed, err := parseMediaText(t, strings.Join([]string{
		"#EXTM3U",
		"#EXT-X-VERSION:3",
		"#EXT-X-TARGETDURATION:6",
		"#EXT-X-MEDIA-SEQUENCE:1041",
		"#EXT-X-PROGRAM-DATE-TIME:2026-10-10T12:00:00Z",
		"#EXTINF:5.973,Bonobo - Kerala",
		"seg1041.ts",
		"#EXT-X-DISCONTINUITY",
		"#EXTINF:6.006,",
		"https://edge.example/seg1042.ts",
		"#EXT-X-UNKNOWN-TAG:1",
	}, "\n"))
	require.NoError(t, err)

	assert.Equal(t, 6*time.Second, parsed.Target)
	assert.False(t, parsed.Ended)
	require.Len(t, parsed.Segments, 2)

	first, second := parsed.Segments[0], parsed.Segments[1]

	assert.Equal(t, "http://radio.example/live/seg1041.ts", first.URI.String())
	assert.Equal(t, int64(1041), first.Sequence)
	assert.Equal(t, 5973*time.Millisecond, first.Duration)
	assert.Equal(t, "Bonobo - Kerala", first.Title)
	assert.Equal(t, int64(-1), first.Offset)
	assert.Equal(t, "https://edge.example/seg1042.ts", second.URI.String())
	assert.Equal(t, int64(1042), second.Sequence)
	assert.Empty(t, second.Title)
}

// TestParseMediaEvent covers an event playlist that ended and a video-on-demand playlist, both of
// which end, and a playlist without a media sequence, which numbers its segments from 0.
func TestParseMediaEvent(t *testing.T) {
	t.Parallel()

	for _, kind := range []string{"EVENT", "VOD"} {
		parsed, err := parseMediaText(t, "#EXTM3U\n#EXT-X-PLAYLIST-TYPE:"+kind+
			"\n#EXT-X-TARGETDURATION:10\n#EXTINF:10,\na.aac\n#EXTINF:4.5,\nb.aac\n#EXT-X-ENDLIST\n")
		require.NoError(t, err)

		assert.True(t, parsed.Ended, kind)
		require.Len(t, parsed.Segments, 2, kind)
		assert.Equal(t, int64(0), parsed.Segments[0].Sequence, kind)
		assert.Equal(t, int64(1), parsed.Segments[1].Sequence, kind)
	}
}

// TestParseMediaRanges covers sub-ranges of one resource. One has its offset, and the next ones
// follow the previous range. It also covers a missing segment.
func TestParseMediaRanges(t *testing.T) {
	t.Parallel()

	parsed, err := parseMediaText(t, strings.Join([]string{
		"#EXTM3U",
		"#EXT-X-TARGETDURATION:6",
		"#EXTINF:6,", "#EXT-X-BYTERANGE:1000@200", "all.aac",
		"#EXTINF:6,", "#EXT-X-BYTERANGE:500", "all.aac",
		"#EXT-X-GAP", "#EXTINF:6,", "gone.aac",
	}, "\n"))
	require.NoError(t, err)
	require.Len(t, parsed.Segments, 3)

	assert.Equal(t, [2]int64{200, 1000}, [2]int64{parsed.Segments[0].Offset, parsed.Segments[0].Length})
	assert.Equal(t, [2]int64{1200, 500}, [2]int64{parsed.Segments[1].Offset, parsed.Segments[1].Length})
	assert.False(t, parsed.Segments[1].Gap)
	assert.True(t, parsed.Segments[2].Gap)
	assert.Equal(t, int64(-1), parsed.Segments[2].Offset)
}

// TestParseMediaRefuses covers what gofi refuses to play:
//   - encrypted segments.
//   - a DRM key.
//   - playlists that break the format.
//
// Among those playlists are ones whose initialization section has no address or a range that
// does not parse, and ones with a second initialization section.
func TestParseMediaRefuses(t *testing.T) {
	t.Parallel()

	header := "#EXTM3U\n#EXT-X-TARGETDURATION:6\n"

	tests := []struct {
		// name names the case.
		name string
		// body is the playlist after its header and target duration.
		body string
		// err is the error expected.
		err error
	}{
		{name: "aes", body: "#EXT-X-KEY:METHOD=AES-128,URI=\"key.bin\"\n#EXTINF:6,\na.ts\n", err: ErrEncrypted},
		{name: "sample aes", body: "#EXT-X-KEY:METHOD=SAMPLE-AES,URI=\"k\"\n", err: ErrDRM},
		{
			name: "drm format", body: "#EXT-X-KEY:METHOD=AES-128,URI=\"k\",KEYFORMAT=\"com.microsoft.playready\"\n",
			err: ErrDRM,
		},
		{name: "map without uri", body: "#EXT-X-MAP:BYTERANGE=\"10@0\"\n", err: ErrBadPlaylist},
		{name: "map bad range", body: "#EXT-X-MAP:URI=\"init.mp4\",BYTERANGE=\"x@0\"\n", err: ErrBadPlaylist},
		{
			name: "second map", body: "#EXT-X-MAP:URI=\"a.mp4\"\n#EXTINF:6,\na.m4s\n#EXT-X-MAP:URI=\"b.mp4\"\n",
			err: ErrBadPlaylist,
		},
		{name: "no extinf", body: "a.ts\n", err: ErrBadPlaylist},
		{name: "bad duration", body: "#EXTINF:six,\na.ts\n", err: ErrBadPlaylist},
		{name: "overflowing duration", body: "#EXTINF:9227000000,\na.ts\n", err: ErrBadPlaylist},
		{name: "not a number", body: "#EXTINF:NaN,\na.ts\n", err: ErrBadPlaylist},
		{name: "bad range", body: "#EXTINF:6,\n#EXT-X-BYTERANGE:x@1\na.ts\n", err: ErrBadPlaylist},
		{name: "bad offset", body: "#EXTINF:6,\n#EXT-X-BYTERANGE:10@x\na.ts\n", err: ErrBadPlaylist},
		{name: "late sequence", body: "#EXTINF:6,\na.ts\n#EXT-X-MEDIA-SEQUENCE:4\n", err: ErrBadPlaylist},
		{name: "bad uri", body: "#EXTINF:6,\nftp://radio.example/a.ts\n", err: ErrBadPlaylist},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := parseMediaText(t, header+tt.body)
			require.ErrorIs(t, err, tt.err)
		})
	}
}

// TestParseMediaKeyNone covers a key tag that turns encryption off, which plays.
func TestParseMediaKeyNone(t *testing.T) {
	t.Parallel()

	parsed, err := parseMediaText(t, "#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXT-X-KEY:METHOD=NONE\n#EXTINF:6,\na.ts\n")
	require.NoError(t, err)
	assert.Len(t, parsed.Segments, 1)
}

// TestParseMediaMap covers an EXT-X-MAP tag, which gives the address of the initialization section
// of fragmented MP4 segments:
//   - its address resolves against the playlist's.
//   - its sub-range is kept.
//   - the same section named again is no second one.
//   - an AES-128 key whose format is the identity one is refused as encryption but not as DRM.
func TestParseMediaMap(t *testing.T) {
	t.Parallel()

	parsed, err := parseMediaText(t, "#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXT-X-MAP:URI=\"init.mp4\",BYTERANGE=\"44@5\"\n"+
		"#EXTINF:6,\na.m4s\n#EXT-X-MAP:URI=\"init.mp4\",BYTERANGE=\"44@5\"\n#EXTINF:6,\nb.m4s\n#EXT-X-ENDLIST\n")
	require.NoError(t, err)
	require.NotNil(t, parsed.Init)
	assert.Equal(t, mediaBase[:strings.LastIndex(mediaBase, "/")+1]+"init.mp4", parsed.Init.URI.String())
	assert.Equal(t, [2]int64{5, 44}, [2]int64{parsed.Init.Offset, parsed.Init.Length})
	assert.Len(t, parsed.Segments, 2)

	whole, err := parseMediaText(t, "#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXT-X-MAP:URI=\"init.mp4\"\n#EXTINF:6,\na.m4s\n")
	require.NoError(t, err)
	assert.Equal(t, [2]int64{-1, 0}, [2]int64{whole.Init.Offset, whole.Init.Length})

	_, err = parseMediaText(t, "#EXTM3U\n#EXT-X-TARGETDURATION:6\n"+
		"#EXT-X-KEY:METHOD=AES-128,URI=\"k\",KEYFORMAT=\"identity\"\n#EXTINF:6,\na.ts\n")
	require.ErrorIs(t, err, ErrEncrypted)
	assert.NotErrorIs(t, err, ErrDRM)
}

// TestParseMediaTargetDuration covers a target duration that does not parse, and lines without one,
// which no media playlist may be.
func TestParseMediaTargetDuration(t *testing.T) {
	t.Parallel()

	_, err := parseMediaText(t, "#EXTM3U\n#EXT-X-TARGETDURATION:soon\n")
	require.ErrorIs(t, err, ErrBadPlaylist)

	base, err := url.Parse(mediaBase)
	require.NoError(t, err)

	_, err = parseMedia(base, []string{"#EXTINF:6,", "a.ts"})
	require.ErrorIs(t, err, ErrBadPlaylist)
}
