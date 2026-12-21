// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestOpen covers streaming an episode from its start. The audio arrives read ahead, with the
// length the feed gives. It is named for its codec by the media type the host sent, or else the
// feed's.
func TestOpen(t *testing.T) {
	t.Parallel()

	served := newHost(t)
	src, _, episodes := subscribed(t, served)

	for _, title := range []string{"Ranged", "Whole"} {
		stream, err := src.Open(t.Context(), refOf(t, src.db, episodes[title]))
		require.NoError(t, err, title)

		got, err := io.ReadAll(stream.Body)
		require.NoError(t, err, title)
		require.NoError(t, stream.Body.Close())

		assert.Equal(t, served.audio, got, title)
		assert.Equal(t, audio.CodecMP3, stream.Codec, title)
		assert.Nil(t, stream.Redial, "an episode ends with its file")
	}

	stream, err := src.Open(t.Context(), refOf(t, src.db, episodes["Ranged"]))
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, 26*time.Second, stream.Length)
}

// TestOpenResumes covers an episode whose connection drops halfway from its start. The source
// requests the rest from the next byte, and the stream delivers the whole file.
func TestOpenResumes(t *testing.T) {
	t.Parallel()

	served := newHost(t)
	src, _, episodes := subscribed(t, served)
	served.dropOnce.Store(true)

	stream, err := src.Open(t.Context(), refOf(t, src.db, episodes["Ranged"]))
	require.NoError(t, err)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err, "the dropped connection resumes")
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, served.audio, got)
	assert.False(t, served.dropOnce.Load(), "the connection dropped")
}

// TestOpenRefuses covers episodes that do not open, without an enclosure's token in the failure:
//   - a format gofi does not decode.
//   - a file the host does not have.
//   - a ref that is no episode's ID.
//   - an episode that is not in the database.
func TestOpenRefuses(t *testing.T) {
	t.Parallel()

	src, _, episodes := subscribed(t, newHost(t))

	_, err := src.Open(t.Context(), refOf(t, src.db, episodes["Mystery"]))
	require.ErrorIs(t, err, errUnknownFormat)

	_, err = src.Open(t.Context(), refOf(t, src.db, episodes["Gone"]))
	require.ErrorIs(t, err, errRefused)

	_, err = src.Open(t.Context(), "https://cdn.example/a.mp3")
	require.ErrorIs(t, err, podcasts.ErrBadRef)

	_, err = src.Open(t.Context(), "9999")
	require.ErrorIs(t, err, podcasts.ErrNoEpisode)

	_, err = src.OpenAt(t.Context(), "9999", time.Second)
	require.ErrorIs(t, err, podcasts.ErrNoEpisode)
}

// TestOpenAt covers opening an episode partway through.
//
// An MP3 from a host that sends ranges starts 10 frames before the offset, for the decoder to refill its state from.
// An M4A cannot start partway through, and nor can an MP3 from a host that sends no ranges.
func TestOpenAt(t *testing.T) {
	t.Parallel()

	served := newHost(t)
	src, _, episodes := subscribed(t, served)

	stream, err := src.OpenAt(t.Context(), refOf(t, src.db, episodes["Ranged"]), 10*time.Second)
	require.NoError(t, err)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())

	assert.InDelta(t, 10*time.Second-spliceLead, stream.Start, float64(time.Millisecond))
	assert.Less(t, len(got), len(served.audio), "the stream starts partway through the file")
	assert.Equal(t, audio.CodecMP3, stream.Codec)

	refusals := map[string]string{
		"Apple": `track is not seekable: the file cannot be opened partway through by byte ranges: "audio/mp4"`,
		"Whole": `track is not seekable: fetch header: the server does not send byte ranges: HTTP 200`,
	}

	for title, want := range refusals {
		_, err = src.OpenAt(t.Context(), refOf(t, src.db, episodes[title]), 10*time.Second)
		require.ErrorIs(t, err, audio.ErrNotSeekable, title)
		require.EqualError(t, err, want, title)
		assert.NotContains(t, err.Error(), "secret", title)
	}

	_, err = src.OpenAt(t.Context(), refOf(t, src.db, episodes["Gone"]), 10*time.Second)
	require.ErrorIs(t, err, errRefused)
}

// TestOpenPrivate covers playing a private feed's episodes.
//
// Their rows keep no audio address. The source's library fetches the feed once, at its full address
// from the secrets store, and finds the audio address there by the episode's GUID. The source opens
// the episode from its start and partway through without fetching the feed again.
func TestOpenPrivate(t *testing.T) {
	t.Parallel()

	served := newHost(t)
	src, _, episodes := subscribedPrivate(t, served)
	added := served.feeds.Load()

	ranged := episodes["Ranged"]
	require.Empty(t, ranged.EnclosureURL)

	stream, err := src.Open(t.Context(), refOf(t, src.db, ranged))
	require.NoError(t, err)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, served.audio, got)
	assert.Equal(t, audio.CodecMP3, stream.Codec)

	stream, err = src.OpenAt(t.Context(), refOf(t, src.db, ranged), 10*time.Second)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.InDelta(t, 10*time.Second-spliceLead, stream.Start, float64(time.Millisecond))

	assert.Equal(t, added+1, served.feeds.Load(), "one fresh fetch found the address")
}

// TestOpenPrivateHides covers the failures of a private feed's episodes for a file the host does
// not have and a host that is gone. Neither shows the token, which is in the address of the feed
// and of the audio.
func TestOpenPrivateHides(t *testing.T) {
	t.Parallel()

	served := newHost(t)
	src, _, episodes := subscribedPrivate(t, served)

	_, err := src.Open(t.Context(), refOf(t, src.db, episodes["Gone"]))
	require.ErrorIs(t, err, errRefused)
	assert.NotContains(t, err.Error(), testToken)

	served.server.Close()

	for _, title := range []string{"Ranged", "Gone"} {
		_, err = src.Open(t.Context(), refOf(t, src.db, episodes[title]))
		require.Error(t, err, title)
		assert.NotContains(t, err.Error(), testToken, title)
		assert.Contains(t, err.Error(), "open episode", title)
	}
}

// TestOpenPrivateNoStore covers a private feed's episode when its library has no secrets store,
// which cannot fetch the feed to find the episode's audio.
func TestOpenPrivateNoStore(t *testing.T) {
	t.Parallel()

	served := newHost(t)
	src, _, episodes := subscribedPrivate(t, served)

	bare := NewSource(src.db, httpx.NewClient(), podcasts.NewLibrary(src.db, httpx.NewClient()))

	_, err := bare.Open(t.Context(), refOf(t, src.db, episodes["Ranged"]))
	require.ErrorIs(t, err, private.ErrNoSecrets)
}

// TestRegistryResume covers resuming an episode through the registry. The decoder starts at the
// offset, and the registry knows the source opens items partway.
func TestRegistryResume(t *testing.T) {
	t.Parallel()

	src, _, episodes := subscribed(t, newHost(t))

	registry := source.NewRegistry()
	registry.Register(source.PodcastKey, source.Player{Open: src, Seek: src})

	item := queue.Item{Source: source.PodcastKey, Ref: refOf(t, src.db, episodes["Ranged"]), Title: "Ranged"}
	require.True(t, open.New(registry, nil, nil).CanOpenAt(&item))

	dec, start, err := open.New(registry, nil, nil).OpenAt(t.Context(), &item, 12*time.Second)
	require.NoError(t, err)

	t.Cleanup(func() { _ = dec.Stream.Close() })

	assert.InDelta(t, 12*time.Second, start, float64(time.Millisecond))
}

// TestEnclosureUserAgent covers an episode's request naming gofi and its version to the host.
func TestEnclosureUserAgent(t *testing.T) {
	t.Parallel()

	agents := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agents <- r.UserAgent()

		_, _ = w.Write([]byte("mp3!"))
	}))
	t.Cleanup(server.Close)

	file := enclosure{client: server.Client(), redact: httpx.Redact, address: server.URL, origin: server.URL}

	resp, err := file.get(t.Context(), nil)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, build.UserAgent(), <-agents)
}
