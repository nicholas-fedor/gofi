// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSongs covers paging through every song with search3 and decoding its fields, and a server
// that sends no result.
func TestSongs(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		assert.Empty(t, query.Get("query"))
		assert.Equal(t, "0", query.Get("albumCount"))

		if query.Get("songOffset") != "0" {
			writeJSON(w, `{"subsonic-response":{"status":"ok"}}`)

			return
		}

		assert.Equal(t, "2", query.Get("songCount"))
		writeJSON(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":[
			{"id":"s1","title":"Angel","album":"Mezzanine","artist":"Massive Attack",
			 "displayAlbumArtist":"Massive Attack","genre":"Trip-Hop","suffix":"flac",
			 "contentType":"audio/flac","size":42,"duration":379,"track":1,"discNumber":1,"year":1998}
		]}}}`)
	})
	client := newClient(t, server, testPassword)

	songs, err := client.Songs(t.Context(), 0, 2)
	require.NoError(t, err)
	require.Len(t, songs, 1)
	assert.Equal(t, Song{
		ID: "s1", Title: "Angel", Album: "Mezzanine", Artist: "Massive Attack",
		DisplayAlbumArtist: "Massive Attack", Genre: "Trip-Hop", Suffix: "flac", ContentType: "audio/flac",
		Size: 42, Duration: 379, Track: 1, DiscNumber: 1, Year: 1998,
	}, songs[0])
	assert.Equal(t, 379*time.Second, songs[0].Length())

	empty, err := client.Songs(t.Context(), 2, 2)
	require.NoError(t, err)
	assert.Empty(t, empty)
}

// TestStream covers a song streaming its original file, and the server answering with an error
// or an unexpected JSON body instead of audio.
func TestStream(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		assert.Equal(t, "raw", query.Get("format"))

		switch query.Get("id") {
		case "s1":
			w.Header().Set("Content-Type", "audio/flac")
			_, _ = w.Write([]byte("fLaC-audio"))
		case "odd":
			writeJSON(w, `{"subsonic-response":{"status":"ok"}}`)
		default:
			writeJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"no song"}}}`)
		}
	})
	client := newClient(t, server, testPassword)

	stream, err := client.Stream(t.Context(), "s1")
	require.NoError(t, err)

	audio, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, "fLaC-audio", string(audio))
	assert.Equal(t, "audio/flac", stream.ContentType)

	_, err = client.Stream(t.Context(), "missing")
	require.ErrorIs(t, err, ErrNotFound)

	_, err = client.Stream(t.Context(), "odd")
	require.ErrorIs(t, err, ErrBadResponse)

	_, err = (&Client{http: client.http, base: client.base, auth: Auth{}}).Stream(t.Context(), "s1")
	require.ErrorIs(t, err, ErrNoCredentials)
}

// TestSongAdded covers reading when the server added a song, and a missing or bad time.
func TestSongAdded(t *testing.T) {
	t.Parallel()

	song := Song{Created: "2024-05-01T10:00:00.123Z"}
	assert.Equal(t, time.Date(2024, time.May, 1, 10, 0, 0, 123_000_000, time.UTC), song.Added())
	assert.True(t, (&Song{Created: "yesterday"}).Added().IsZero())
}

// TestScan covers reading the scan state, and a server that sends none.
func TestScan(t *testing.T) {
	t.Parallel()

	var reported atomic.Bool

	reported.Store(true)

	server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		if !reported.Load() {
			writeJSON(w, `{"subsonic-response":{"status":"ok"}}`)

			return
		}

		writeJSON(w, `{"subsonic-response":{"status":"ok","scanStatus":{"scanning":false,"count":6,
			"folderCount":3,"lastScan":"2026-10-07T10:00:00Z"}}}`)
	})
	client := newClient(t, server, testPassword)

	got, err := client.Scan(t.Context())
	require.NoError(t, err)
	assert.Equal(t, ScanStatus{LastScan: "2026-10-07T10:00:00Z", Count: 6, Scanning: false}, got)

	reported.Store(false)

	got, err = client.Scan(t.Context())
	require.NoError(t, err)
	assert.Equal(t, ScanStatus{}, got)
}
