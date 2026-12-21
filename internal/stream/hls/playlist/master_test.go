// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// masterBase is the address the master playlists of the tests come from.
const masterBase = "http://radio.example/live/master.m3u8"

// parseMasterText parses the text of a master playlist from http://radio.example/live/master.m3u8.
//
// Parameters:
//   - t: the test.
//   - body: the playlist text, header included.
//
// Returns:
//   - *[Master]: the playlist.
func parseMasterText(t *testing.T, body string) *Master {
	t.Helper()

	base, err := url.Parse(masterBase)
	require.NoError(t, err)

	parsed, err := Parse(base, []byte(body))
	require.NoError(t, err)
	require.NotNil(t, parsed.Master)

	return parsed.Master
}

// TestParseMaster covers a master playlist's variants and audio renditions:
//   - each variant's address, bandwidth, codecs, and audio group.
//   - the renditions of TYPE=AUDIO, with or without a playlist of their own.
//   - the other renditions, comments, and I-frame variants, which are left out.
func TestParseMaster(t *testing.T) {
	t.Parallel()

	parsed := parseMasterText(t, strings.Join([]string{
		"#EXTM3U",
		"# a comment",
		`#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="aac",NAME="English",DEFAULT=YES,URI="audio/en.m3u8"`,
		`#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="aac",NAME="Main"`,
		`#EXT-X-MEDIA:TYPE=SUBTITLES,GROUP-ID="subs",NAME="English",URI="subs.m3u8"`,
		`#EXT-X-I-FRAME-STREAM-INF:BANDWIDTH=50000,URI="iframes.m3u8"`,
		`#EXT-X-STREAM-INF:BANDWIDTH=48000,CODECS="mp4a.40.5"`,
		"low.m3u8",
		`#EXT-X-STREAM-INF:BANDWIDTH=900000,CODECS="avc1.4d401f,mp4a.40.2",AUDIO="aac"`,
		"https://video.example/high.m3u8",
	}, "\n"))

	require.Len(t, parsed.variants, 2)
	assert.Equal(t, "http://radio.example/live/low.m3u8", parsed.variants[0].uri.String())
	assert.Equal(t, int64(48000), parsed.variants[0].bandwidth)
	assert.Equal(t, []string{"mp4a.40.5"}, parsed.variants[0].codecs)
	assert.Equal(t, "https://video.example/high.m3u8", parsed.variants[1].uri.String())
	assert.Equal(t, []string{"avc1.4d401f", "mp4a.40.2"}, parsed.variants[1].codecs)
	assert.Equal(t, "aac", parsed.variants[1].audio)

	require.Len(t, parsed.audio, 2)
	assert.Equal(t, "http://radio.example/live/audio/en.m3u8", parsed.audio[0].uri.String())
	assert.True(t, parsed.audio[0].isDefault)
	assert.Nil(t, parsed.audio[1].uri)
}

// TestParseMasterRefuses covers a variant or rendition whose URI does not resolve.
func TestParseMasterRefuses(t *testing.T) {
	t.Parallel()

	base, err := url.Parse(masterBase)
	require.NoError(t, err)

	for _, body := range []string{
		"#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\nftp://radio.example/a.m3u8\n",
		"#EXTM3U\n#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"a\",URI=\"ftp://x/a.m3u8\"\n#EXT-X-STREAM-INF:BANDWIDTH=1\na.m3u8\n",
	} {
		_, err = Parse(base, []byte(body))
		require.ErrorIs(t, err, ErrBadPlaylist)
	}
}

// TestChoose covers picking a variant:
//   - the audio-only variant with the highest bandwidth is picked over the others.
//   - a variant of unknown codecs is picked over one with video.
//   - the lowest of the variants with video is picked when only they are left.
//   - a video variant's own audio rendition plays instead of it when it has one.
func TestChoose(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// variants are the playlist's EXT-X-STREAM-INF lines and URIs.
		variants string
		// want is the address of the media playlist chosen.
		want string
		// codecs are the codecs chosen.
		codecs []string
	}{
		{
			name: "highest audio only",
			variants: `#EXT-X-STREAM-INF:BANDWIDTH=48000,CODECS="mp4a.40.5"` + "\nlow.m3u8\n" +
				`#EXT-X-STREAM-INF:BANDWIDTH=128000,CODECS="mp4a.40.2"` + "\nhigh.m3u8\n" +
				`#EXT-X-STREAM-INF:BANDWIDTH=2000000,CODECS="avc1.4d401f,mp4a.40.2"` + "\nvideo.m3u8\n",
			want: "http://radio.example/live/high.m3u8", codecs: []string{"mp4a.40.2"},
		},
		{
			name: "unknown before video",
			variants: `#EXT-X-STREAM-INF:BANDWIDTH=2000000,CODECS="avc1.4d401f,mp4a.40.2"` + "\nvideo.m3u8\n" +
				`#EXT-X-STREAM-INF:BANDWIDTH=96000` + "\nplain.m3u8\n",
			want: "http://radio.example/live/plain.m3u8", codecs: nil,
		},
		{
			name: "lowest video",
			variants: `#EXT-X-STREAM-INF:BANDWIDTH=2000000,CODECS="avc1.4d401f,mp4a.40.2"` + "\nhigh.m3u8\n" +
				`#EXT-X-STREAM-INF:BANDWIDTH=500000,CODECS="avc1.4d401f,mp4a.40.2"` + "\nlow.m3u8\n",
			want: "http://radio.example/live/low.m3u8", codecs: []string{"avc1.4d401f", "mp4a.40.2"},
		},
		{
			name: "video with its own audio",
			variants: `#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a",NAME="Main",URI="audio/main.m3u8"` + "\n" +
				`#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a",NAME="Alt",DEFAULT=YES,URI="audio/alt.m3u8"` + "\n" +
				`#EXT-X-STREAM-INF:BANDWIDTH=500000,CODECS="avc1.4d401f,mp4a.40.2",AUDIO="a"` + "\nlow.m3u8\n",
			want: "http://radio.example/live/audio/alt.m3u8", codecs: []string{"mp4a.40.2"},
		},
		{
			name: "video whose audio group has no playlist",
			variants: `#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a",NAME="Main"` + "\n" +
				`#EXT-X-STREAM-INF:BANDWIDTH=500000,CODECS="avc1.4d401f,mp4a.40.2",AUDIO="a"` + "\nlow.m3u8\n",
			want: "http://radio.example/live/low.m3u8", codecs: []string{"avc1.4d401f", "mp4a.40.2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			picked, err := parseMasterText(t, "#EXTM3U\n"+tt.variants).Choose()
			require.NoError(t, err)

			assert.Equal(t, tt.want, picked.URI.String())
			assert.Equal(t, tt.codecs, picked.Codecs)
		})
	}
}

// TestChooseNothing covers a master playlist without variants.
func TestChooseNothing(t *testing.T) {
	t.Parallel()

	empty := &Master{variants: nil, audio: nil}

	_, err := empty.Choose()
	require.ErrorIs(t, err, ErrNoAudio)
}

// TestClassOf covers classing a variant by its codecs.
func TestClassOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, classAudio, classOf([]string{"mp4a.40.2"}))
	assert.Equal(t, classAudio, classOf([]string{"MP4A.40.2", "ac-3", "Opus", "fLaC"}))
	assert.Equal(t, classUnknown, classOf(nil))
	assert.Equal(t, classVideo, classOf([]string{"avc1.4d401f", "mp4a.40.2"}))
	assert.Equal(t, []string{"mp4a.40.2"}, splitCodecs(" mp4a.40.2 , "))
}
