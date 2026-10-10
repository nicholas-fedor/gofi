// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// pixel returns a one-pixel PNG.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []byte: the image.
func pixel(t *testing.T) []byte {
	t.Helper()

	var out bytes.Buffer

	require.NoError(t, png.Encode(&out, image.NewGray(image.Rect(0, 0, 1, 1))))

	return out.Bytes()
}

// TestArt covers each video's art: the largest thumbnail of a video a search listed, the square
// cover of a YouTube Music song, and the standard thumbnail of a video gofi has not listed, such
// as one in a restored queue.
func TestArt(t *testing.T) {
	t.Parallel()

	img := pixel(t)
	server := newMediaServer(t, img)
	yt := newFake(t,
		fakeRule{Match: "ytsearch", Cat: fixturePath(t, "search.json")},
		fakeRule{Match: "--print", Cat: fixturePath(t, "video.json")},
		fakeRule{Match: "", Stdout: "{}"},
	)
	src := newTestSource(t, yt, server)

	_, err := src.Search(t.Context(), "night drive", 5)
	require.NoError(t, err)

	_, _, err = src.Link(t.Context(), "https://music.youtube.com/watch?v=Xb1-3_zQ0aA")
	require.NoError(t, err)

	for _, ref := range []string{"nTR4o5Qy9dk", "Xb1-3_zQ0aA", "zzzzzzzzzzz"} {
		body, kind, artErr := src.Art(t.Context(), ref)
		require.NoError(t, artErr, ref)

		got, readErr := io.ReadAll(body)
		require.NoError(t, readErr)
		require.NoError(t, body.Close())

		assert.Equal(t, img, got)
		assert.Equal(t, "image/png", kind)
	}

	assert.Equal(t, []string{
		"/vi/nTR4o5Qy9dk/hq720.jpg", "/fakeCoastlineCover=w544-h544-l90-rj", "/vi/zzzzzzzzzzz/hqdefault.jpg",
	}, server.requestPaths())
}

// TestArtMissing covers a playlist without a thumbnail, a thumbnail that is gone, and one that
// fails to come.
func TestArtMissing(t *testing.T) {
	t.Parallel()

	server := newMediaServer(t, pixel(t))
	server.refuse("gone", http.StatusNotFound)
	server.refuse("down", http.StatusServiceUnavailable)

	src := newTestSource(t, newFake(t), server)

	_, _, err := src.Art(t.Context(), "PLfakeNightDriveMix0000000000000001")
	require.ErrorIs(t, err, sources.ErrNoArt)

	src.thumbs.keep("goneVideo00", []thumbnail{{URL: "https://i.ytimg.com/vi/goneVideo00/x.jpg?sig=gone"}})
	src.thumbs.keep("downVideo00", []thumbnail{{URL: "https://i.ytimg.com/vi/downVideo00/x.jpg?sig=down"}})

	_, _, err = src.Art(t.Context(), "goneVideo00")
	require.ErrorIs(t, err, sources.ErrNoArt)

	_, _, err = src.Art(t.Context(), "downVideo00")
	require.ErrorIs(t, err, ErrRefused)
	require.NotErrorIs(t, err, sources.ErrNoArt)
}

// TestPickThumb covers choosing a thumbnail: the largest square one, else the largest, else the
// last, and none for no http link.
func TestPickThumb(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "https://b", pickThumb([]thumbnail{
		{URL: "https://a", Width: 1280, Height: 720},
		{URL: "https://b", Width: 544, Height: 544},
		{URL: "https://c", Width: 120, Height: 120},
	}))
	assert.Equal(t, "https://a", pickThumb([]thumbnail{{URL: "https://a", Width: 720, Height: 404}, {URL: "https://c"}}))
	assert.Equal(t, "https://c", pickThumb([]thumbnail{{URL: "https://a"}, {URL: "https://c"}}))
	assert.Empty(t, pickThumb([]thumbnail{{URL: "data:image/png;base64,AA"}}))
	assert.Empty(t, pickThumb(nil))
}

// TestThumbsBound covers the memory of thumbnails, which keeps the latest refs alone.
func TestThumbsBound(t *testing.T) {
	t.Parallel()

	memory := newThumbs()

	for i := range thumbLimit + 1 {
		memory.keep("ref"+strconv.Itoa(i), []thumbnail{{URL: "https://i.ytimg.com/" + strconv.Itoa(i)}})
	}

	memory.keep("ref5", []thumbnail{{URL: "https://i.ytimg.com/again"}})

	assert.Empty(t, memory.get("ref0"), "the oldest is dropped")
	assert.Equal(t, "https://i.ytimg.com/again", memory.get("ref5"))
	assert.Len(t, memory.urls, thumbLimit)

	memory.keep("", []thumbnail{{URL: "https://x"}})
	memory.keep("none", nil)
	assert.Empty(t, memory.get("none"))
}
