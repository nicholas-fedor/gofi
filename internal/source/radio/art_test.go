// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// pngHead is the start of a PNG file, enough for a server to send as one.
var pngHead = []byte("\x89PNG\r\n\x1a\n")

// artServer returns a server that answers as a station's art host:
//   - /logo.png is a PNG.
//   - /page is an HTML page, as a station's home page in StreamUrl is.
//   - /gone is not found.
//   - /broken fails.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *httptest.Server: the server, closed when the test ends.
func artServer(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/logo.png":
			resp.Header().Set("Content-Type", "image/png")
			_, _ = resp.Write(pngHead)
		case "/page":
			resp.Header().Set("Content-Type", "text/html")
			_, _ = resp.Write([]byte("<html></html>"))
		case "/gone":
			http.NotFound(resp, req)
		default:
			http.Error(resp, "broken", http.StatusInternalServerError)
		}
	}))
	t.Cleanup(server.Close)

	return server
}

// TestArt covers fetching the art a station named:
//   - an image, with its media type.
//   - a page and an image that is gone, which have no art.
//   - a server failure, which is not a lack of art. The art cache may try the link again later.
//   - a public station's link to the user's own network, which is refused.
//   - a link to the user's own network that came from no stream, such as a logo the directory
//     lists, which is refused too.
func TestArt(t *testing.T) {
	t.Parallel()

	server := artServer(t)
	src := NewSource(httpx.NewClient())
	station := server.URL + "/stream"

	for _, path := range []string{"/logo.png", "/page", "/gone", "/broken"} {
		src.links.name(server.URL+path, station)
	}

	body, mediaType, err := src.Art(t.Context(), server.URL+"/logo.png")
	require.NoError(t, err)

	data, err := io.ReadAll(body)
	require.NoError(t, err)
	require.NoError(t, body.Close())
	assert.Equal(t, pngHead, data)
	assert.Equal(t, "image/png", mediaType)

	for _, link := range []string{server.URL + "/page", server.URL + "/gone"} {
		_, _, err = src.Art(t.Context(), link)
		require.ErrorIs(t, err, source.ErrNoArt, link)
	}

	_, _, err = src.Art(t.Context(), server.URL+"/broken")
	require.Error(t, err)
	require.NotErrorIs(t, err, source.ErrNoArt)

	// A fresh source has no open connection to the server, which the guard would reuse unchecked.
	public := NewSource(httpx.NewClient())
	public.links.name(server.URL+"/logo.png", "https://station.example/stream")

	_, _, err = public.Art(t.Context(), server.URL+"/logo.png")
	require.Error(t, err, "a public station may not lead to the user's own network")
	require.NotErrorIs(t, err, source.ErrNoArt)

	_, _, err = NewSource(httpx.NewClient()).Art(t.Context(), server.URL+"/logo.png")
	require.Error(t, err, "a link no stream named may not reach the user's own network")
	require.NotErrorIs(t, err, source.ErrNoArt)
}

// TestArtLinksBound covers the art links a source remembers: the latest 64, the oldest going first,
// and a link named again keeping one place.
func TestArtLinksBound(t *testing.T) {
	t.Parallel()

	links := NewSource(httpx.NewClient()).links

	links.name("", "https://station.example/stream")
	assert.Empty(t, links.order, "no link is no art")

	for i := range keptLinks + 1 {
		links.name("https://art.example/"+strconv.Itoa(i), "https://station.example/stream")
	}

	links.name("https://art.example/64", "https://other.example/stream")

	_, kept := links.namedBy("https://art.example/0")
	assert.False(t, kept, "the oldest link goes")

	station, kept := links.namedBy("https://art.example/64")
	assert.True(t, kept)
	assert.Equal(t, "https://other.example/stream", station, "the latest station that named it")
	assert.Len(t, links.order, keptLinks)
	assert.Equal(t, "https://art.example/1", links.order[0])
}
